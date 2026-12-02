#pragma once
#include "core/AdapterName.h"
#include "core/NetworkProtocol.h"
namespace geekoc::vpn {
enum class SetupFailure : uint32_t { Other, ForeignName, PreviousAdapter, NamePending, Route };
struct WindowsPlan {
    Plan network;
    uint8_t profileKey[32]{};
    char16_t alias[MaxAdapterName+1]{};
    uint16_t category = 0; // 0: Windows default, 1: public, 2: private
};
}
