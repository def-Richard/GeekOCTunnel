#pragma once
#include <string_view>

namespace geekoc {
constexpr size_t MaxAdapterName = 48;
inline bool adapterCharacter(char16_t c) {
    return (c >= u'a' && c <= u'z') || (c >= u'A' && c <= u'Z') ||
        (c >= u'0' && c <= u'9') || (c >= 0x3400 && c <= 0x9fff) ||
        c == u'-' || c == u'_' || c == u' ';
}
inline bool validAdapterName(std::u16string_view name) {
    if (name.empty() || name.size() > MaxAdapterName || name.front()==u' ' || name.back()==u' ') return false;
    for (auto c : name) if (!adapterCharacter(c)) return false;
    return true;
}
}
