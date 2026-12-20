#include "core/NetworkProtocol.h"
#include "core/IPv4Plan.h"
#include "core/SessionDiagnostics.h"
#ifdef __APPLE__
#include "platform/macos/Routes.h"
#endif
#include <QtTest>
using namespace geekoc::vpn;
class NetworkPlanTests : public QObject {
    Q_OBJECT
    Plan base() { Plan p; p.address = 0xc0000202; p.gateway = 0x7f000001; p.routeCount = 1; p.routes[0] = {0xc0000200, 24}; p.dnsCount = 1; p.dns[0] = 0xc0000201; return p; }
private slots:
#ifdef __APPLE__
    void macSplitRoutes() {
        auto p = base();
        p.routes[p.routeCount++] = {0xc0000280, 25}; // redundant include
        p.excludes[p.excludeCount++] = {0xc0000240, 26};
        p.excludes[p.excludeCount++] = {0xc0000242, 32}; // nested exclude
        p.excludes[p.excludeCount++] = {0xc00002fc, 31};
        p.excludes[p.excludeCount++] = {0xc00002ff, 32};
        p.excludes[p.excludeCount++] = {0xcb007100, 24}; // unrelated
        const auto result = macTunnelPlan(p);
        QVERIFY(result && valid(*result));
        QCOMPARE(result->excludeCount, 0u);
        for (uint32_t host = 0; host < 256; ++host) {
            int hits = 0;
            for (uint32_t i = 0; i < result->routeCount; ++i) {
                const auto r = result->routes[i];
                QVERIFY(r.prefix >= 24 && contains(p.routes[0], r.network));
                hits += contains(r, 0xc0000200 + host);
            }
            QCOMPARE(hits, int(host < 64 || (host >= 128 && host < 252) || host == 254));
        }
    }
    void macUnsafeRoutes() {
        auto p = base();
        p.excludeCount = 1;
        p.excludes[0] = {p.dns[0], 32};
        QVERIFY(!macTunnelPlan(p));
        p.dnsCount = 0;
        p.excludes[0] = {0xc0000000, 16};
        QVERIFY(!macTunnelPlan(p));
        p.excludes[0].prefix = 33;
        QVERIFY(!macTunnelPlan(p));
        p.routes[0] = {0x0a000000, 8};
        p.excludeCount = 4;
        for (uint32_t i = 0; i < p.excludeCount; ++i)
            p.excludes[i] = {0x0a000001 + (i << 22), 32};
        QVERIFY(valid(p));
        QVERIFY(!macTunnelPlan(p)); // expansion exceeds the helper's route limit
    }
#endif
    void dualStackIPv4Only() {
        char gateway[]="198.51.100.1";
        oc_split_include v4{"192.0.2.0/255.255.255.0",nullptr};
        oc_split_include v6{"2001:db8::/48",&v4}, excluded{"2001:db8:1::/64",nullptr};
        oc_ip_info info{}; info.addr="192.0.2.2"; info.addr6="2001:db8::2"; info.gateway_addr=gateway;
        info.mtu=1400; info.split_includes=&v6; info.split_excludes=&excluded;
        info.dns[0]="2001:db8::53"; info.dns[1]="203.0.113.53";
        PlanDiagnostics diag; auto plan=ipv4Plan(info,diag);
        QVERIFY(valid(plan)); QCOMPARE(plan.routeCount,2u); QCOMPARE(plan.excludeCount,0u); QCOMPARE(plan.dnsCount,1u); QCOMPARE(diag.included,1u);
        QVERIFY(diag.offeredV6); QCOMPARE(diag.skippedDns,1); QCOMPARE(diag.skippedExcludes,1); QCOMPARE(diag.skippedRoutes,1);
        const auto reason=[&]()->QByteArray{try {PlanDiagnostics d; ipv4Plan(info,d);return {};}catch(const std::runtime_error &err){return err.what();}};
        info.dns[1]=nullptr; PlanDiagnostics onlyV6Dns; QCOMPARE(ipv4Plan(info,onlyV6Dns).dnsCount,0u);
        excluded.route="192.0.2.1/32"; PlanDiagnostics excludeDiag; auto excludedPlan=ipv4Plan(info,excludeDiag); QCOMPARE(excludedPlan.excludeCount,1u); info.split_excludes=nullptr;
        v6.next=nullptr; QCOMPARE(reason(),"missing_ipv4_split_routes"); info.split_includes=&v4;
        v4.route="0.0.0.0/0"; QCOMPARE(reason(),"full_tunnel_not_supported");
        v4.route="198.51.100.0/24"; QCOMPARE(reason(),"route_covers_gateway");
        v4.route="192.0.2.0/255.0.255.0"; QCOMPARE(reason(),"invalid_route_mask");
        v4.route="192.0.2.0/45"; QCOMPARE(reason(),"invalid_ipv4_prefix");
        info.addr=nullptr; QCOMPARE(reason(),"missing_tunnel_ipv4");
    }
    void diagnosticBoundaries() {
        QVERIFY(authenticationRejected(nullptr, "Login failed: please re-enter the password."));
        QVERIFY(authenticationRejected("denied", ""));
        QVERIFY(authenticationRejected(nullptr, "Invalid credentials."));
        QVERIFY(!authenticationRejected(nullptr, "Please enter your password."));
        QVERIFY(!authenticationRejected(nullptr, "If login failed, contact your administrator."));
        QVERIFY(!authenticationRejected(nullptr, "private server response"));
        auto p = base();
        auto details = networkDetails(p, 1);
        QCOMPARE(details.value("address").toString(), QString("192.0.2.2"));
        QCOMPARE(details.value("routes").toArray()[0].toObject().value("destination").toString(), QString("192.0.2.0/24"));
        QCOMPARE(details.value("dns").toArray(), QJsonArray{"192.0.2.1"});
        p.dnsCount = 0; QVERIFY(networkDetails(p, 1).value("dns").toArray().isEmpty());
        p.routeCount = MaxRoutes + 1; QVERIFY(networkDetails(p, 1).isEmpty());
        QCOMPARE(QString(protocolDiagnostic("SSL negotiation with %s\n")), QString("tls_negotiating"));
        QCOMPARE(QString(protocolDiagnostic("Established DTLS connection (using GnuTLS). Ciphersuite %s.\n")), QString("dtls_connected"));
        QCOMPARE(QString(protocolDiagnostic("DTLS handshake failed: %s\n")), QString("dtls_fallback"));
        QVERIFY(!retryableFailure("dtls_fallback"));
        QVERIFY(protocolDiagnostic("Set-Cookie: session-token=private\n") == nullptr);
        QVERIFY(protocolDiagnostic("%s\n") == nullptr);
        QVERIFY(protocolDiagnostic("POST / password=private\n") == nullptr);
        QCOMPARE(QString(certificateIssue("certificate expired")), QString("certificate_expired"));
        QCOMPARE(QString(certificateIssue("private server text")), QString("certificate_invalid"));
        for (const char *code : {"connection_lost","gateway_unreachable","dns_resolution_failed","tls_handshake_failed"}) QVERIFY(retryableFailure(code));
        for (const char *code : {"authentication_rejected","authentication_failed","certificate_rejected","permission_denied","route_conflict","cancelled","network_cleanup_unconfirmed"}) QVERIFY(!retryableFailure(code));
        QCOMPARE(reconnectDelay(0), 2); QCOMPARE(reconnectDelay(2), 8); QCOMPARE(reconnectDelay(100), 60);
    }
    void safetyBoundary() {
        auto p = base(); QVERIFY(valid(p));
        p.routes[0] = {0, 0}; QVERIFY(!valid(p));
        p = base(); p.gateway = 0xc0000203; QVERIFY(!valid(p));
        p = base(); p.routes[0].prefix = 33; QVERIFY(!valid(p));
        p = base(); p.routeCount = MaxRoutes + 1; QVERIFY(!valid(p));
        p = base(); p.dns[0] = 0xc6336401; QVERIFY(!valid(p));
        p = base(); p.routeCount = 2; p.routes[1] = p.routes[0]; QVERIFY(!valid(p));
        p = base(); p.address = 0xe0000001; QVERIFY(!valid(p));
        p = base(); p.mtu = 65535; QVERIFY(!valid(p));
    }
    void packetBounds() {
        unsigned char packet[20] = {0x45, 0, 0, 20}; QVERIFY(ipv4Packet(packet, 20));
        QVERIFY(!ipv4Packet(packet, 19)); packet[0] = 0x65; QVERIFY(!ipv4Packet(packet, 20));
        packet[0] = 0x4f; QVERIFY(!ipv4Packet(packet, 20));
        packet[0] = 0x45; packet[3] = 21; QVERIFY(!ipv4Packet(packet, 20));
    }
};
QTEST_GUILESS_MAIN(NetworkPlanTests)
#include "network_plan_test.moc"
