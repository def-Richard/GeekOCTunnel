#include "platform/macos/Transport.h"
#include "platform/macos/Routes.h"
#import <Foundation/Foundation.h>
#import <SystemConfiguration/SystemConfiguration.h>
#include <arpa/inet.h>
#include <fcntl.h>
#include <net/if_utun.h>
#include <net/route.h>
#include <signal.h>
#include <sys/file.h>
#include <sys/ioctl.h>
#include <sys/kern_control.h>
#include <sys/sys_domain.h>
#include <sys/sysctl.h>
#include <vector>
#include <thread>
#include <atomic>
#include <launch.h>
#include <sys/stat.h>
#import <Security/Security.h>

using namespace geekoc::vpn;
static NSString *ip(uint32_t address) {
  struct in_addr a{htonl(address)};
  char out[INET_ADDRSTRLEN];
  return @(inet_ntop(AF_INET, &a, out, sizeof(out)));
}
static void run(NSString *path, NSArray<NSString *> *args) {
  NSTask *task = [[NSTask alloc] init];
  task.executableURL = [NSURL fileURLWithPath:path];
  task.arguments = args;
  task.environment =
      @{@"PATH" : @"/usr/bin:/bin:/usr/sbin:/sbin", @"LC_ALL" : @"C"};
  task.standardOutput = [NSFileHandle fileHandleWithNullDevice];
  task.standardError = [NSFileHandle fileHandleWithNullDevice];
  check([task launchAndReturnError:nil], "network_setup_failed");
  [task waitUntilExit];
  check(task.terminationStatus == 0, "network_setup_failed");
}
static void rejectConflicts(const Plan &plan) {
  int mib[] = {CTL_NET, PF_ROUTE, 0, AF_INET, NET_RT_DUMP, 0};
  size_t size = 0;
  check(sysctl(mib, 6, nullptr, &size, nullptr, 0) == 0, "route_read_failed");
  std::vector<char> data(size);
  check(sysctl(mib, 6, data.data(), &size, nullptr, 0) == 0,
        "route_read_failed");
  for (size_t pos = 0; pos < size;) {
    auto *m = reinterpret_cast<const rt_msghdr *>(data.data() + pos);
    check(size - pos >= sizeof(*m) && m->rtm_msglen >= sizeof(*m) &&
              m->rtm_msglen <= size - pos,
          "route_read_failed");
    pos += m->rtm_msglen;
    // A gateway's cloned host entries cache lookups. Its parent route is
    // checked separately, including any configured non-default prefix.
    constexpr int cachedHost = RTF_HOST | RTF_GATEWAY | RTF_WASCLONED;
    if ((m->rtm_flags & (cachedHost | RTF_STATIC | RTF_PINNED)) == cachedHost)
      continue;
    const char *cur = reinterpret_cast<const char *>(m + 1),
               *end = data.data() + pos;
    uint32_t dest = 0, maskBits = 0;
    bool ipv4 = false;
    for (int i = 0; i < RTAX_MAX; ++i)
      if (m->rtm_addrs & (1 << i)) {
        check(end - cur >= 2, "route_read_failed");
        auto *sa = reinterpret_cast<const sockaddr *>(cur);
        auto step = std::max(4, (sa->sa_len + 3) & ~3);
        check(step <= end - cur, "route_read_failed");
        if (i == RTAX_DST)
          ipv4 = sa->sa_family == AF_INET;
        if ((i == RTAX_DST || i == RTAX_NETMASK) && sa->sa_len > 4) {
          uint32_t word = 0;
          memcpy(&word, cur + 4, std::min(4, sa->sa_len - 4));
          (i == RTAX_DST ? dest : maskBits) = ntohl(word);
        }
        cur += step;
      }
    if (m->rtm_flags & RTF_HOST)
      maskBits = UINT32_MAX;
    if (!ipv4 || !maskBits)
      continue;
    for (unsigned i = 0; i < plan.routeCount; ++i) {
      auto common = maskBits & mask(plan.routes[i].prefix);
      if ((dest & common) == (plan.routes[i].network & common))
        throw PlatformError("route_conflict", EEXIST);
    }
  }
}
// Only the installed core running in the current desktop login may request a tunnel.
static bool authorized(int socket, SecRequirementRef requirement) {
  uid_t uid;
  gid_t gid;
  struct stat console{};
  audit_token_t token{};
  socklen_t size = sizeof(token);
  if (getpeereid(socket, &uid, &gid) || uid == 0 || stat("/dev/console", &console) ||
      uid != console.st_uid || getsockopt(socket, SOL_LOCAL, LOCAL_PEERTOKEN, &token, &size) ||
      size != sizeof(token))
    return false;
  NSDictionary *attributes = @{(__bridge NSString *)kSecGuestAttributeAudit :
                                   [NSData dataWithBytes:&token length:sizeof(token)]};
  SecCodeRef code = nullptr;
  if (SecCodeCopyGuestWithAttributes(nullptr, (__bridge CFDictionaryRef)attributes,
                                     kSecCSDefaultFlags, &code) != errSecSuccess)
    return false;
  CFURLRef url = nullptr;
  bool valid = SecCodeCheckValidity(code, kSecCSDefaultFlags, requirement) == errSecSuccess &&
               SecCodeCopyPath(code, kSecCSDefaultFlags, &url) == errSecSuccess &&
               [[(__bridge NSURL *)url path] isEqualToString:@"/Applications/GeekOCTunnel.app/Contents/MacOS/geekoctunnel-core"];
  if (url) CFRelease(url);
  CFRelease(code);
  return valid;
}
static void serve(int client) {
  @autoreleasepool {
    geekoc::vpn::Handle control(client), tun, lock;
    MacReply reply{};
    SCDynamicStoreRef store = nullptr;
    bool started = false;
    try {
      timeval deadline{10, 0};
      setsockopt(control.get(), SOL_SOCKET, SO_RCVTIMEO, &deadline,
                 sizeof(deadline));
      Plan request;
      transfer(control.get(), &request, sizeof(request), false);
      const auto effective = macTunnelPlan(request);
      if (!effective)
        throw PlatformError("unsupported_network_plan", ENOTSUP);
      const auto &plan = *effective;
      lock.reset(open("/private/var/run/geekoctunnel.lock",
                      O_CREAT | O_RDWR | O_NOFOLLOW | O_CLOEXEC, 0600));
      check(lock.get() >= 0 && flock(lock.get(), LOCK_EX) == 0,
            "network_lock_failed");
      rejectConflicts(plan);
      tun.reset(socket(PF_SYSTEM, SOCK_DGRAM, SYSPROTO_CONTROL));
      ctl_info info{};
      strlcpy(info.ctl_name, UTUN_CONTROL_NAME, sizeof(info.ctl_name));
      check(ioctl(tun.get(), CTLIOCGINFO, &info) == 0, "tun_open_failed");
      sockaddr_ctl utun{};
      utun.sc_len = sizeof(utun);
      utun.sc_family = AF_SYSTEM;
      utun.ss_sysaddr = AF_SYS_CONTROL;
      utun.sc_id = info.ctl_id;
      check(connect(tun.get(), reinterpret_cast<sockaddr *>(&utun),
                    sizeof(utun)) == 0,
            "tun_create_failed");
      socklen_t size = sizeof(reply.name);
      check(getsockopt(tun.get(), SYSPROTO_CONTROL, UTUN_OPT_IFNAME, reply.name,
                       &size) == 0,
            "tun_create_failed");
      NSString *name = @(reply.name);
      run(@"/sbin/ifconfig", @[
        name, @"inet", ip(plan.address), ip(plan.address), @"netmask",
        @"255.255.255.255", @"mtu", @(plan.mtu).stringValue, @"up"
      ]);
      for (unsigned i = 0; i < plan.routeCount; ++i) {
        auto r = plan.routes[i];
        run(@"/sbin/route", @[
          @"-n", @"add", @"-net",
          [NSString stringWithFormat:@"%@/%u", ip(r.network), r.prefix],
          @"-interface", name
        ]);
      }
      if (plan.dnsCount) {
        store = SCDynamicStoreCreate(nullptr, CFSTR("GeekOCTunnel"), nullptr,
                                     nullptr);
        check(store, "dns_setup_failed");
        NSMutableArray *servers = [NSMutableArray array];
        for (unsigned i = 0; i < plan.dnsCount; ++i)
          [servers addObject:ip(plan.dns[i])];
        NSString *key = [NSString
            stringWithFormat:@"State:/Network/Service/GeekOCTunnel-%@/DNS",
                             name];
        NSDictionary *dns = @{
          @"ServerAddresses" : servers,
          @"InterfaceName" : name,
          @"SupplementalMatchDomains" : @[ @"" ]
        };
        check(SCDynamicStoreAddTemporaryValue(store, (__bridge CFStringRef)key,
                                              (__bridge CFDictionaryRef)dns),
              "dns_setup_failed");
      }
      lock.reset();
      transfer(control.get(), &reply, sizeof(reply), true);
      passFd(control.get(), tun.get(), true);
      started = true;
      pollfd p{control.get(), POLLIN, 0};
      while (poll(&p, 1, -1) < 0 && errno == EINTR) {
      }
    } catch (const PlatformError &e) {
      reply.error = e.code ? e.code : EIO;
      if (!started)
        (void)write(control.get(), &reply, sizeof(reply));
    }
    if (store)
      CFRelease(store);
    tun.reset();
    if (started) {
      for (int i = 0; i < 100 && if_nametoindex(reply.name); ++i)
        usleep(50000);
      char clean = !if_nametoindex(reply.name);
      (void)write(control.get(), &clean, 1);
    }
  }
}

int main(int argc, char **argv) {
  if (geteuid() != 0 || argc != 2) return 2;
  signal(SIGPIPE, SIG_IGN);
  SecRequirementRef requirement = nullptr;
  @autoreleasepool {
    if (SecRequirementCreateWithString((__bridge CFStringRef)@(argv[1]), kSecCSDefaultFlags,
                                       &requirement) != errSecSuccess) return 2;
  }
  int *fds = nullptr;
  size_t count = 0;
  if (launch_activate_socket("Control", &fds, &count) || count != 1) return 2;
  geekoc::vpn::Handle listener(fds[0]);
  free(fds);
  if (fcntl(listener.get(), F_SETFL, 0) < 0) return 2;
  fcntl(listener.get(), F_SETFD, FD_CLOEXEC);
  static std::atomic<unsigned> active{0};
  for (;;) {
    geekoc::vpn::Handle client(accept(listener.get(), nullptr, nullptr));
    if (client.get() < 0) {
      if (errno == EINTR) continue;
      return 1;
    }
    @autoreleasepool {
      if (active >= 8 || !authorized(client.get(), requirement)) continue;
      fcntl(client.get(), F_SETFD, FD_CLOEXEC);
      ++active;
      std::thread([fd = client.release()] { serve(fd); --active; }).detach();
    }
  }
}
