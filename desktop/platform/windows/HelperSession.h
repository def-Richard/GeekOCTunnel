#pragma once
#include "WinHandles.h"
#include "InterfaceCleanup.h"
#include "AdapterPlan.h"
#include "core/NetworkProtocol.h"
#include <sddl.h>
#include <shellapi.h>
#include <algorithm>
#include <limits>
#include <mutex>

namespace geekoc::vpn {
class HelperSession {
    Handle process_, control_, data_, ioStop_{CreateEventW(nullptr, TRUE, FALSE, nullptr)};
    std::mutex controlMutex_;
    bool started_ = false;
    bool stopSent_ = false;
    NET_LUID adapter_{};
    unsigned category_ = 0;
    static Handle pipe(const std::wstring &name) {
        HANDLE raw = nullptr; check(OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &raw), "token_query_failed"); Handle token(raw);
        DWORD bytes = 0; GetTokenInformation(token.get(), TokenUser, nullptr, 0, &bytes);
        std::string storage(bytes, '\0');
        check(GetTokenInformation(token.get(), TokenUser, storage.data(), bytes, &bytes), "token_query_failed");
        wchar_t *user = nullptr;
        check(ConvertSidToStringSidW(reinterpret_cast<TOKEN_USER *>(storage.data())->User.Sid, &user), "sid_failed");
        const auto sddl = L"D:P(A;;GA;;;SY)(A;;GA;;;" + std::wstring(user) + L")"; LocalFree(user);
        PSECURITY_DESCRIPTOR descriptor = nullptr;
        check(ConvertStringSecurityDescriptorToSecurityDescriptorW(sddl.c_str(), SDDL_REVISION_1, &descriptor, nullptr), "pipe_acl_failed");
        SECURITY_ATTRIBUTES attributes{sizeof(attributes), descriptor, FALSE};
        Handle result(CreateNamedPipeW(name.c_str(), PIPE_ACCESS_DUPLEX | FILE_FLAG_OVERLAPPED | FILE_FLAG_FIRST_PIPE_INSTANCE,
            PIPE_TYPE_MESSAGE | PIPE_READMODE_MESSAGE | PIPE_WAIT | PIPE_REJECT_REMOTE_CLIENTS,
            1, 256 * 1024, 256 * 1024, 5000, &attributes));
        LocalFree(descriptor); check(result.valid(), "pipe_create_failed"); return result;
    }
    static void accept(HANDLE pipe, HANDLE stop, DWORD expectedPid) {
        Handle event(CreateEventW(nullptr, TRUE, FALSE, nullptr)); OVERLAPPED operation{}; operation.hEvent = event.get();
        if (!ConnectNamedPipe(pipe, &operation)) {
            const auto error = GetLastError();
            if (error == ERROR_IO_PENDING) {
                HANDLE waits[]{stop, event.get()};
                const auto wait = WaitForMultipleObjects(2, waits, FALSE, 10000);
                DWORD bytes = 0;
                if (wait != WAIT_OBJECT_0 + 1) {
                    CancelIoEx(pipe, &operation); GetOverlappedResult(pipe, &operation, &bytes, TRUE);
                    throw WinError("helper_connect_timeout", ERROR_TIMEOUT);
                }
                check(GetOverlappedResult(pipe, &operation, &bytes, FALSE), "helper_connect_failed");
            } else check(error == ERROR_PIPE_CONNECTED, "helper_connect_failed");
        }
        DWORD pid = 0;
        check(GetNamedPipeClientProcessId(pipe, &pid) && pid == expectedPid, "helper_peer_mismatch");
    }
public:
    ~HelperSession() { stop(); }
    bool transportLost() {
        std::lock_guard guard(controlMutex_);
        return started_ && process_.valid() && WaitForSingleObject(process_.get(), 0) == WAIT_OBJECT_0;
    }
    uint64_t adapterLuid() const { return adapter_.Value; }
    unsigned category() const { return category_; }
    HANDLE start(const std::string &key, const WindowsPlan &plan, HANDLE cancelled) {
        const std::wstring id(key.begin(), key.end());
        check(valid(plan.network), "invalid_network_plan");
        adapter_.Value = 0;
        const auto prefix = L"\\\\.\\pipe\\GeekOCTunnel-" + id;
        { std::lock_guard guard(controlMutex_); stopSent_=false; control_ = pipe(prefix + L"-control"); }
        data_ = pipe(prefix + L"-data");
        const auto executable = sibling(L"geekoctunnel-helper.exe");
        const auto arguments = L"--parent " + std::to_wstring(GetCurrentProcessId()) + L" --session " + id;
        SHELLEXECUTEINFOW launch{}; launch.cbSize = sizeof(launch); launch.fMask = SEE_MASK_NOCLOSEPROCESS | SEE_MASK_NOASYNC | SEE_MASK_FLAG_NO_UI;
        launch.lpVerb = L"runas"; launch.lpFile = executable.c_str(); launch.lpParameters = arguments.c_str(); launch.nShow = SW_HIDE;
        if (!ShellExecuteExW(&launch)) {
            const auto error = GetLastError();
            throw WinError(error == ERROR_CANCELLED ? "permission_denied" : "helper_launch_failed", error);
        }
        {
            std::lock_guard guard(controlMutex_);
            process_.reset(launch.hProcess);
        }
        const auto pid = GetProcessId(process_.get());
        accept(control_.get(), cancelled, pid); accept(data_.get(), cancelled, pid);
        check(WaitForSingleObject(cancelled, 0) == WAIT_TIMEOUT, "cancelled");
        WindowsPlan copy = plan;
        check(transfer(control_.get(), true, &copy, sizeof(copy), cancelled), "helper_plan_failed");
        Reply response;
        check(transfer(control_.get(), false, &response, sizeof(response), cancelled, 30000), "helper_setup_failed");
        if (response.magic == Magic) adapter_.Value = response.luid;
        if (response.magic != Magic || response.phase != 1 || response.error) {
            const char *reason="network_setup_failed";
            if (response.magic==Magic && response.error) {
                switch (static_cast<SetupFailure>(response.reserved)) {
                case SetupFailure::ForeignName: reason="adapter_name_conflict"; break;
                case SetupFailure::PreviousAdapter: reason="previous_adapter_busy"; break;
                case SetupFailure::NamePending: reason="adapter_name_pending"; break;
                case SetupFailure::Route: reason="route_conflict"; break;
                default: break;
                }
            }
            throw WinError(reason,response.error);
        }
        category_ = response.reserved;
        {
            std::lock_guard guard(controlMutex_);
            started_ = true;
        }
        return data_.release(); // OpenConnect owns this handle after successful attachment.
    }
    void requestStop() {
        std::lock_guard guard(controlMutex_);
        if (control_.valid() && !stopSent_) { unsigned char command = 1; stopSent_=transfer(control_.get(), true, &command, 1, ioStop_.get(), 1000); }
    }
    bool stop() {
        requestStop();
        std::lock_guard guard(controlMutex_);
        bool clean = true;
        const auto deadline = GetTickCount64() + 22000;
        const auto remaining = [&] {
            const auto now = GetTickCount64();
            return now >= deadline ? DWORD(0) : DWORD(std::min<ULONGLONG>(deadline - now, std::numeric_limits<DWORD>::max()));
        };
        if (process_.valid()) {
            if (started_) {
                Reply response;
                clean = transfer(control_.get(), false, &response, sizeof(response), ioStop_.get(), remaining())
                    && response.magic == Magic && response.phase == 2 && response.error == 0;
            }
            if (WaitForSingleObject(process_.get(), remaining()) != WAIT_OBJECT_0) clean = false;
            else if (adapter_.Value) {
                // A lost final pipe reply is recoverable once the helper exited and its interface is gone.
                clean = interfaceRemovalStatus(adapter_) == NO_ERROR;
            } else {
                DWORD code = STILL_ACTIVE;
                clean &= GetExitCodeProcess(process_.get(), &code) && code == 0;
            }
        }
        control_.reset(); data_.reset(); process_.reset(); started_ = false;
        return clean;
    }
};
}
