#pragma once
#include <winsock2.h>
#include <ws2tcpip.h>
#include <windows.h>
#include <iphlpapi.h>

namespace geekoc::vpn {
// Alias lookup can outlive the adapter. Only a row in the current interface table
// can establish which GUID actually owns a name.
inline DWORD interfaceNameOwner(const wchar_t *name, GUID &owner) {
    PMIB_IF_TABLE2 table = nullptr;
    const auto error = GetIfTable2(&table);
    if (error) return error;
    owner = {};
    for (ULONG i = 0; i < table->NumEntries; ++i) {
        const auto &row = table->Table[i];
        if (_wcsicmp(row.Alias, name) == 0) { owner = row.InterfaceGuid; break; }
    }
    FreeMibTable(table);
    return NO_ERROR;
}
// Query the table: an invalid single-row query is not proof that an adapter disappeared.
inline DWORD interfaceRemovalStatus(NET_LUID luid) {
        PMIB_IF_TABLE2 table = nullptr;
        const auto error = GetIfTable2(&table);
        if (error) return error;
        bool found = false;
        for (ULONG i = 0; i < table->NumEntries; ++i)
            found |= table->Table[i].InterfaceLuid.Value == luid.Value;
        FreeMibTable(table);
        return found ? ERROR_BUSY : NO_ERROR;
}
inline DWORD waitForInterfaceRemoval(NET_LUID luid) {
    for (int attempt = 0; attempt < 400; ++attempt) {
        const DWORD status = interfaceRemovalStatus(luid);
        if (status != ERROR_BUSY) return status;
        Sleep(50);
    }
    return ERROR_TIMEOUT;
}
}
