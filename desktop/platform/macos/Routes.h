#pragma once
#include "core/NetworkProtocol.h"
#include <optional>

namespace geekoc::vpn {
// Install only the portion owned by this utun. Excluded traffic keeps the
// system's original next hop, even when the physical gateway changes.
inline std::optional<Plan> macTunnelPlan(const Plan &source) {
  if (!valid(source))
    return std::nullopt;
  Plan result = source;
  result.routeCount = result.excludeCount = 0;
  const auto append = [&](auto &self, Route route) -> bool {
    bool split = false;
    for (uint32_t i = 0; i < source.excludeCount; ++i) {
      const auto &excluded = source.excludes[i];
      if (excluded.prefix <= route.prefix && contains(excluded, route.network))
        return true;
      if (excluded.prefix > route.prefix && contains(route, excluded.network))
        split = true;
    }
    if (split) {
      // A strictly narrower exclusion implies route.prefix < 32.
      const uint32_t prefix = route.prefix + 1;
      const uint32_t half = uint32_t(1) << (32 - prefix);
      return self(self, Route{route.network, prefix}) &&
             self(self, Route{route.network + half, prefix});
    }
    if (result.routeCount == MaxRoutes)
      return false;
    result.routes[result.routeCount++] = route;
    return true;
  };
  for (uint32_t i = 0; i < source.routeCount; ++i) {
    const auto &route = source.routes[i];
    bool covered = false;
    for (uint32_t j = 0; j < source.routeCount; ++j) {
      const auto &other = source.routes[j];
      if (other.prefix < route.prefix && contains(other, route.network)) {
        covered = true;
        break;
      }
    }
    if (!covered && !append(append, route))
      return std::nullopt;
  }
  // Reject empty results and DNS servers that would escape the tunnel.
  if (!valid(result))
    return std::nullopt;
  return result;
}
} // namespace geekoc::vpn
