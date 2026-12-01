#pragma once
#include <netlistmgr.h>
#include <wrl/client.h>

namespace geekoc::vpn {
// NLM categories belong to networks. Never change a network shared with another adapter.
inline unsigned inspectCategory(INetworkListManager *manager, const GUID &adapter, unsigned requested) {
    using Microsoft::WRL::ComPtr;
    ComPtr<IEnumNetworkConnections> connections;
    if (FAILED(manager->GetNetworkConnections(&connections))) return 0;
    ComPtr<INetworkConnection> item;
    ULONG count=0;
    while (connections->Next(1, item.ReleaseAndGetAddressOf(), &count)==S_OK) {
        GUID id{};
        if (FAILED(item->GetAdapterId(&id)) || !IsEqualGUID(id,adapter)) continue;
        ComPtr<INetwork> network;
        NLM_NETWORK_CATEGORY current;
        if (FAILED(item->GetNetwork(&network)) || FAILED(network->GetCategory(&current))) return 0;
        if (requested && requested!=unsigned(current)+1 && current!=NLM_NETWORK_CATEGORY_DOMAIN_AUTHENTICATED) {
            ComPtr<IEnumNetworkConnections> members;
            if (FAILED(network->GetNetworkConnections(&members))) return unsigned(current)+1;
            ComPtr<INetworkConnection> member;
            HRESULT hr;
            bool owns=false;
            while ((hr=members->Next(1,member.ReleaseAndGetAddressOf(),&count))==S_OK) {
                if (FAILED(member->GetAdapterId(&id)) || !IsEqualGUID(id,adapter)) return unsigned(current)+1;
                owns=true;
            }
            if (owns && hr==S_FALSE && SUCCEEDED(network->SetCategory(NLM_NETWORK_CATEGORY(requested-1)))) {
                if (FAILED(network->GetCategory(&current))) return 0;
            }
        }
        return unsigned(current)+1;
    }
    return 0;
}
inline unsigned configureCategory(NET_LUID luid, unsigned requested) {
    GUID id{};
    if (ConvertInterfaceLuidToGuid(&luid,&id)!=NO_ERROR || FAILED(CoInitializeEx(nullptr,COINIT_MULTITHREADED))) return 0;
    unsigned actual=0;
    {
        Microsoft::WRL::ComPtr<INetworkListManager> manager;
        if (SUCCEEDED(CoCreateInstance(CLSID_NetworkListManager,nullptr,CLSCTX_ALL,IID_PPV_ARGS(&manager)))) {
            // A new adapter may take a few seconds to acquire an NLM network.
            for (unsigned attempt=0;;++attempt) {
                actual=inspectCategory(manager.Get(),id,requested);
                if ((actual && (!requested || requested==actual || actual==3)) || attempt==15) break;
                Sleep(250);
            }
        }
    }
    CoUninitialize();
    return actual;
}
}
