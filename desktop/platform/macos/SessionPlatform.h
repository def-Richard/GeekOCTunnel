#pragma once
#include "Transport.h"
#include <QCoreApplication>
#include <Security/Security.h>
#include <csignal>
#include <fcntl.h>
#include <mutex>

namespace geekoc::vpn {
using CommandSocket = int;
constexpr int InvalidCommand = -1;
class StopEvent : public Handle {
  Handle writer_;

public:
  StopEvent() {
    int fds[2];
    check(pipe(fds) == 0, "cancel_setup_failed");
    reset(fds[0]);
    writer_.reset(fds[1]);
    fcntl(fds[1], F_SETFL, O_NONBLOCK);
  }
  void set() { (void)write(writer_.get(), "x", 1); }
};
inline QString openconnectLibrary() {
  return QCoreApplication::applicationDirPath() +
         "/../Frameworks/libopenconnect.5.dylib";
}
inline void initializePlatform() { signal(SIGPIPE, SIG_IGN); }
inline void writeCommand(int fd, char value) { (void)write(fd, &value, 1); }
inline int tunnelArgument(int fd) { return fd; }
inline int readInput(char *buf, size_t size, bool wait = false) {
  pollfd in{STDIN_FILENO, POLLIN, 0};
  int ready = poll(&in, 1, wait ? -1 : 200);
  if (!ready || (ready < 0 && errno == EINTR))
    return 0;
  auto n = ready < 0 ? -1 : read(STDIN_FILENO, buf, size);
  return n > 0 ? int(n) : -1;
}
inline bool writeOutput(const QByteArray &bytes) {
  try {
    transfer(STDOUT_FILENO, const_cast<char *>(bytes.constData()), bytes.size(),
             true);
    return true;
  } catch (...) {
    return false;
  }
}
inline QByteArray readSecret(const QString &target) {
  const auto key = target.toUtf8();
  void *data = nullptr;
  UInt32 size = 0;
  if (SecKeychainFindGenericPassword(nullptr, 12, "GeekOCTunnel", key.size(),
                                     key.data(), &size, &data,
                                     nullptr) != errSecSuccess)
    return {};
  QByteArray result(static_cast<const char *>(data), size);
  SecKeychainItemFreeContent(nullptr, data);
  return result;
}
inline bool writeSecret(const QString &target, const QByteArray &bytes) {
  const auto key = target.toUtf8();
  auto status = SecKeychainAddGenericPassword(
      nullptr, 12, "GeekOCTunnel", key.size(), key.data(), bytes.size(),
      bytes.data(), nullptr);
  if (status != errSecDuplicateItem)
    return status == errSecSuccess;
  SecKeychainItemRef item = nullptr;
  status =
      SecKeychainFindGenericPassword(nullptr, 12, "GeekOCTunnel", key.size(),
                                     key.data(), nullptr, nullptr, &item);
  if (status != errSecSuccess)
    return false;
  status = SecKeychainItemModifyAttributesAndData(item, nullptr, bytes.size(),
                                                  bytes.data());
  CFRelease(item);
  return status == errSecSuccess;
}
class HelperSession {
  Handle control_;
  std::mutex mutex_;
  QString name_;

public:
  QString interfaceName() const { return name_; }
  bool transportLost() {
    std::lock_guard lock(mutex_);
    if (control_.get() < 0)
      return false;
    pollfd p{control_.get(), POLLIN, 0};
    return poll(&p, 1, 0) > 0;
  }
  int start(const std::string &, Plan plan, int cancel) {
    pollfd stopped{cancel, POLLIN, 0};
    if (poll(&stopped, 1, 0) > 0)
      throw PlatformError("cancelled", ECANCELED);
    auto addr = address("/private/var/run/io.github.def-richard.geekoctunnel.sock");
    Handle conn(socket(AF_UNIX, SOCK_STREAM, 0));
    check(conn.get() >= 0 && connect(conn.get(), reinterpret_cast<sockaddr *>(&addr),
                                    sizeof(addr)) == 0, "mac_helper_missing");
    uid_t uid;
    gid_t gid;
    check(getpeereid(conn.get(), &uid, &gid) == 0 && uid == 0,
          "helper_peer_mismatch");
    timeval timeout{12, 0};
    setsockopt(conn.get(), SOL_SOCKET, SO_RCVTIMEO, &timeout, sizeof(timeout));
    transfer(conn.get(), &plan, sizeof(plan), true);
    MacReply reply{};
    transfer(conn.get(), &reply, sizeof(reply), false);
    if (reply.error == ENOTSUP)
      throw PlatformError("unsupported_network_plan", reply.error);
    if (reply.error)
      throw PlatformError(reply.error == EEXIST ? "route_conflict"
                                                : "network_setup_failed",
                          reply.error);
    name_ = QString::fromLatin1(reply.name,
                                strnlen(reply.name, sizeof(reply.name)));
    int fd = passFd(conn.get(), -1, false);
    std::lock_guard lock(mutex_);
    control_.reset(conn.release());
    return fd;
  }
  void requestStop() {
    std::lock_guard lock(mutex_);
    if (control_.get() >= 0)
      shutdown(control_.get(), SHUT_WR);
  }
  bool stop() {
    requestStop();
    bool clean = true;
    {
      std::lock_guard lock(mutex_);
      if (control_.get() >= 0) {
        char ack = 0;
        clean = read(control_.get(), &ack, 1) == 1 && ack == 1;
        control_.reset();
      }
    }
    return clean;
  }
};
} // namespace geekoc::vpn
