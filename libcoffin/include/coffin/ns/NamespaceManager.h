/**
 * @file NamespaceManager.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Orchestrates all Linux namespace creation for a container.
 */

#ifndef COFFIN_NS_NAMESPACEMANAGER_H
#define COFFIN_NS_NAMESPACEMANAGER_H

#ifdef __linux__

#include "coffin/ns/CgroupNamespace.h"
#include "coffin/ns/IpcNamespace.h"
#include "coffin/ns/MountNamespace.h"
#include "coffin/ns/NetworkNamespace.h"
#include "coffin/ns/PidNamespace.h"
#include "coffin/ns/UserNamespace.h"
#include "coffin/ns/UtsNamespace.h"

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
    NamespaceManager(std::filesystem::path rootfs, std::string hostname);

    /**
     * @name NamespaceManager
     * @brief Construct a NamespaceManager with the hostname "coffin".
     * @param rootfs Path to the container root filesystem.
     */
    explicit NamespaceManager(std::filesystem::path rootfs);

    /**
     * @name setup
     * @brief Set up all namespaces in the correct order.
     *
     * Order: user -> PID -> IPC -> UTS -> cgroup -> network -> mount.
     * The first step that fails stops the setup, so that a container never
     * runs without its isolation.
     *
     * @throws coffin::CoffinException if any namespace cannot be set up.
     */
    void setup();

    /**
     * @name addBindMount
     * @brief Add a bind mount to be set up during mount namespace setup.
     * @param mount The bind mount.
     */
    void addBindMount(BindMount mount);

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
    /// @name user_ns_
    /// @brief User namespace.
    UserNamespace user_ns_;
    /// @name mount_ns_
    /// @brief Mount namespace.
    MountNamespace mount_ns_;
    /// @name pid_ns_
    /// @brief PID namespace.
    PidNamespace pid_ns_;
    /// @name ipc_ns_
    /// @brief IPC namespace.
    IpcNamespace ipc_ns_;
    /// @name uts_ns_
    /// @brief UTS namespace.
    UtsNamespace uts_ns_;
    /// @name cgroup_ns_
    /// @brief Cgroup namespace.
    CgroupNamespace cgroup_ns_;
    /// @name network_ns_
    /// @brief Network namespace.
    NetworkNamespace network_ns_;
    /// @name is_set_up_
    /// @brief Whether setup() has been called.
    bool is_set_up_ = false;
};

}  // namespace coffin::ns

#endif  // __linux__
#endif  // COFFIN_NS_NAMESPACEMANAGER_H
