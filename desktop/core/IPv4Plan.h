#pragma once
#include "NetworkProtocol.h"
#ifdef _WIN32
#include <winsock2.h>
#endif
#include <QHostAddress>
#include <stdexcept>
#ifdef _MSC_VER
#define __attribute__(x)
#endif
#include <openconnect.h>
#ifdef _MSC_VER
#undef __attribute__
#endif

namespace geekoc::vpn {
struct PlanDiagnostics {
    bool offeredV6 = false;
    int skippedRoutes = 0, skippedExcludes = 0, skippedDns = 0;
    uint32_t included = 0;
};
inline Plan ipv4Plan(const oc_ip_info &info, PlanDiagnostics &diag) {
    const auto check = [](bool ok, const char *code) { if (!ok) throw std::runtime_error(code); };
    Plan plan;
    diag.offeredV6 = (info.addr6 && *info.addr6) || (info.netmask6 && *info.netmask6);
    check(info.addr && *info.addr, "missing_tunnel_ipv4");
    const QHostAddress address(QString::fromUtf8(info.addr));
    check(address.protocol() == QAbstractSocket::IPv4Protocol && unicast(address.toIPv4Address()), "invalid_tunnel_ipv4");
    plan.address = address.toIPv4Address();
    const QHostAddress gateway(QString::fromUtf8(info.gateway_addr));
    check(gateway.protocol() != QAbstractSocket::IPv6Protocol, "ipv6_transport_gateway");
    check(gateway.protocol() == QAbstractSocket::IPv4Protocol && gateway.toIPv4Address(), "invalid_gateway_ipv4");
    plan.gateway = gateway.toIPv4Address();
    check(info.mtu >= 576 && info.mtu <= 1500, "unsupported_tunnel_mtu");
    plan.mtu = info.mtu;
    const auto addRoute = [&](uint32_t ip, uint32_t prefix, bool exclude) {
        check(prefix != 0, "full_tunnel_not_supported");
        Route next{ip & mask(prefix), prefix};
        check(unicast(next.network), "invalid_route_network");
        check(!contains(next, plan.gateway), "route_covers_gateway");
        auto *routes = exclude ? plan.excludes : plan.routes;
        auto &count = exclude ? plan.excludeCount : plan.routeCount;
        for (uint32_t i=0; i<count; ++i)
            if (routes[i].network==next.network && routes[i].prefix==prefix) return;
        check(count < MaxRoutes, "too_many_routes");
        routes[count++] = next;
    };
    for (bool exclude : {true, false}) {
        for (auto *r = exclude ? info.split_excludes : info.split_includes; r; r=r->next) {
            const auto parts = QString::fromUtf8(r->route).split('/');
            check(parts.size()==2 && !parts[1].isEmpty(), exclude ? "invalid_exclude_format" : "invalid_route_format");
            const QHostAddress ip(parts[0]);
            bool numeric = false;
            uint32_t prefix = parts[1].toUInt(&numeric);
            if (ip.protocol()==QAbstractSocket::IPv6Protocol) {
                check(numeric && prefix<=128, "invalid_ipv6_prefix");
                if (exclude) ++diag.skippedExcludes; else ++diag.skippedRoutes;
                continue;
            }
            check(ip.protocol()==QAbstractSocket::IPv4Protocol, exclude ? "invalid_exclude_format" : "invalid_route_address");
            if (!numeric) {
                const QHostAddress netmask(parts[1]);
                check(netmask.protocol()==QAbstractSocket::IPv4Protocol, "invalid_route_mask");
                const auto bits=netmask.toIPv4Address();
                prefix=0; while (prefix<32 && (bits & (uint32_t(1) << (31-prefix)))) ++prefix;
                check(bits==mask(prefix), "invalid_route_mask");
            }
            check(prefix<=32, "invalid_ipv4_prefix");
            addRoute(ip.toIPv4Address(),prefix,exclude);
        }
    }
    check(info.split_includes, "full_tunnel_not_supported");
    check(plan.routeCount, "missing_ipv4_split_routes");
    diag.included = plan.routeCount;
    for (auto dns : info.dns) if (dns && *dns) {
        const QHostAddress ip(QString::fromUtf8(dns));
        if (ip.protocol()==QAbstractSocket::IPv6Protocol) { ++diag.skippedDns; continue; }
        const auto v4 = ip.toIPv4Address();
        check(ip.protocol()==QAbstractSocket::IPv4Protocol && unicast(v4), "invalid_dns_ipv4");
        plan.dns[plan.dnsCount++]=v4;
        bool routed=false;
        for (uint32_t i=0;i<plan.routeCount;++i) routed |= contains(plan.routes[i],v4);
        if (!routed) addRoute(v4,32,false);
    }
    return plan;
}
}
