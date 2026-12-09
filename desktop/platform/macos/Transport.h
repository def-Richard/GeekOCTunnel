#pragma once
#include "core/NetworkProtocol.h"
#include <cerrno>
#include <cstring>
#include <net/if.h>
#include <poll.h>
#include <stdexcept>
#include <string>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>
#include <utility>

namespace geekoc::vpn {
struct PlatformError : std::runtime_error {
  int code;
  PlatformError(const char *text, int value = errno)
      : std::runtime_error(text), code(value) {}
};
inline void check(bool ok, const char *text) {
  if (!ok)
    throw PlatformError(text);
}
class Handle {
  int fd_;

public:
  explicit Handle(int fd = -1) : fd_(fd) {}
  ~Handle() { reset(); }
  Handle(const Handle &) = delete;
  int get() const { return fd_; }
  int release() { return std::exchange(fd_, -1); }
  void reset(int next = -1) {
    if (fd_ >= 0)
      close(fd_);
    fd_ = next;
  }
};
inline sockaddr_un address(const std::string &path) {
  sockaddr_un addr{};
  addr.sun_family = AF_UNIX;
  addr.sun_len = sizeof(addr);
  check(path.size() < sizeof(addr.sun_path), "invalid_session");
  strcpy(addr.sun_path, path.c_str());
  return addr;
}
inline void transfer(int socket, void *data, size_t size, bool writing) {
  auto *p = static_cast<char *>(data);
  while (size) {
    auto n = writing ? write(socket, p, size) : read(socket, p, size);
    if (n < 0 && errno == EINTR)
      continue;
    check(n > 0, "helper_disconnected");
    p += n;
    size -= size_t(n);
  }
}
struct MacReply {
  int error;
  char name[IFNAMSIZ];
};
inline int passFd(int socket, int fd, bool sending) {
  char byte = 0;
  iovec io{&byte, 1};
  alignas(cmsghdr) char control[CMSG_SPACE(sizeof(int))]{};
  msghdr msg{};
  msg.msg_iov = &io;
  msg.msg_iovlen = 1;
  msg.msg_control = control;
  msg.msg_controllen = sizeof(control);
  auto *c = CMSG_FIRSTHDR(&msg);
  if (sending) {
    c->cmsg_level = SOL_SOCKET;
    c->cmsg_type = SCM_RIGHTS;
    c->cmsg_len = CMSG_LEN(sizeof(int));
    memcpy(CMSG_DATA(c), &fd, sizeof(fd));
    check(sendmsg(socket, &msg, 0) == 1, "tunnel_transport_failed");
    return -1;
  }
  check(recvmsg(socket, &msg, 0) == 1, "tunnel_transport_failed");
  c = CMSG_FIRSTHDR(&msg);
  check(c && !(msg.msg_flags & MSG_CTRUNC) && c->cmsg_level == SOL_SOCKET &&
            c->cmsg_type == SCM_RIGHTS && c->cmsg_len == CMSG_LEN(sizeof(int)),
        "tunnel_transport_failed");
  memcpy(&fd, CMSG_DATA(c), sizeof(fd));
  return fd;
}
} // namespace geekoc::vpn
