/**
 * @file NamespaceManager.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Orchestrates all Linux namespace creation for a container.
 */

#ifndef COFFIN_NS_NAMESPACEMANAGER_H
#define COFFIN_NS_NAMESPACEMANAGER_H

#ifdef __linux__

#include "coffin/ns/UserNamespace.h"
#include "coffin/ns/MountNamespace.h"
#include "coffin/ns/PidNamespace.h"
#include "coffin/ns/IpcNamespace.h"
#include "coffin/ns/UtsNamespace.h"
#include "coffin/ns/CgroupNamespace.h"
#include "coffin/ns/NetworkNamespace.h"

#include <filesystem>
#include <memory>
#include <string>

namespace coffin::ns {

/**
 * @name NamespaceManager
 * @brief Orchestrates all namespace creation in the correct order.
 *
 * Creates and manages all Linux namespaces needed for a container:
 * user, mount, PID, IPC, UTS, cgroup, and network. Uses unshare()
 * with appropriate flags. RAII cleanup on destruction tears down
 * namespaces in reverse order.
 */
class NamespaceManager {
public:
    /**
     * @name NamespaceManager
     * @brief Construct a NamespaceManager for the given rootfs and hostname.
     * @param rootfs Path to the container root filesystem.
     * @param hostname Hostname for the container.
     */
    NamespaceManager(std::filesystem::path rootfs, std::string hostname = "coffin");

    /**
     * @name ~NamespaceManager
     * @brief Destructor. RAII cleanup of all namespaces.
     */
    ~NamespaceManager() = default;

    NamespaceManager(const NamespaceManager&) = delete;
    NamespaceManager& operator=(const NamespaceManager&) = delete;
    NamespaceManager(NamespaceManager&&) = default;
    NamespaceManager& operator=(NamespaceManager&&) = default;

    /**
     * @name setup
     * @brief Set up all namespaces in the correct order.
     *
     * Order: user -> mount -> PID -> IPC -> UTS -> cgroup -> network.
     * Each namespace that fails to set up is logged and skipped if the
     * error is due to insufficient privileges (EPERM). Critical failures
     * are propagated.
     *
     * @throws coffin::CoffinException on critical setup failure.
     */
    void setup();

    /**
     * @name addBindMount
     * @brief Add a bind mount to be set up during mount namespace setup.
     * @param source Host path.
     * @param target Container-relative target path.
     * @param read_only Whether to mount read-only.
     */
    void addBindMount(const std::filesystem::path& source,
                      const std::filesystem::path& target,
                      bool read_only = false);

    /**
     * @name isSetUp
     * @brief Check whether setup() has been successfully called.
     * @return True if the namespace manager has completed setup.
     */
    [[nodiscard]] bool isSetUp() const noexcept;

    /**
     * @name userNamespace
     * @brief Access the user namespace.
     * @return Const reference to the UserNamespace.
     */
    [[nodiscard]] const UserNamespace& userNamespace() const noexcept;

    /**
     * @name mountNamespace
     * @brief Access the mount namespace.
     * @return Const reference to the MountNamespace.
     */
    [[nodiscard]] const MountNamespace& mountNamespace() const noexcept;

    /**
     * @name pidNamespace
     * @brief Access the PID namespace.
     * @return Const reference to the PidNamespace.
     */
    [[nodiscard]] const PidNamespace& pidNamespace() const noexcept;

    /**
     * @name utsNamespace
     * @brief Access the UTS namespace.
     * @return Const reference to the UtsNamespace.
     */
    [[nodiscard]] const UtsNamespace& utsNamespace() const noexcept;

private:
    UserNamespace user_ns_;           ///< User namespace.
    MountNamespace mount_ns_;         ///< Mount namespace.
    PidNamespace pid_ns_;             ///< PID namespace.
    IpcNamespace ipc_ns_;             ///< IPC namespace.
    UtsNamespace uts_ns_;             ///< UTS namespace.
    CgroupNamespace cgroup_ns_;       ///< Cgroup namespace.
    NetworkNamespace network_ns_;     ///< Network namespace.
    bool is_set_up_ = false;          ///< Whether setup() has been called.
};

} // namespace coffin::ns

#endif // __linux__
#endif // COFFIN_NS_NAMESPACEMANAGER_H
