/**
 * @file IpcNamespace.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief IPC namespace isolation for containers.
 */

#ifndef COFFIN_NS_IPCNAMESPACE_H
#define COFFIN_NS_IPCNAMESPACE_H

#ifdef __linux__

namespace coffin::ns {

/**
 * @name IpcNamespace
 * @brief Creates an IPC namespace for container isolation.
 *
 * Uses CLONE_NEWIPC to isolate System V IPC objects, POSIX message
 * queues, and shared memory segments.
 */
class IpcNamespace {
public:
    /**
     * @name IpcNamespace
     * @brief Default constructor.
     */
    IpcNamespace() = default;

    /**
     * @name ~IpcNamespace
     * @brief Default destructor.
     */
    ~IpcNamespace() = default;

    IpcNamespace(const IpcNamespace&) = delete;
    IpcNamespace& operator=(const IpcNamespace&) = delete;
    IpcNamespace(IpcNamespace&&) = default;
    IpcNamespace& operator=(IpcNamespace&&) = default;

    /**
     * @name setup
     * @brief Create the IPC namespace via unshare(CLONE_NEWIPC).
     * @throws coffin::CoffinException on failure.
     */
    void setup();

    /**
     * @name isSetUp
     * @brief Check whether setup() has been successfully called.
     * @return True if the IPC namespace has been set up.
     */
    [[nodiscard]] bool isSetUp() const noexcept;

private:
    bool is_set_up_ = false;  ///< Whether setup() has been called.
};

}  // namespace coffin::ns

#endif  // __linux__
#endif  // COFFIN_NS_IPCNAMESPACE_H
