/**
 * @file NamespaceManager.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Orchestrates all Linux namespace creation for a container.
 */

#include <filesystem>
#include <string>
#ifdef __linux__

#include "coffin/common/exceptions/SystemException.h"
#include "coffin/ns/MountNamespace.h"
#include "coffin/ns/NamespaceManager.h"

#include <cerrno>
#include <sched.h>
#include <utility>

namespace coffin::ns {

/**
 * @name NamespaceManager
 * @brief Construct a NamespaceManager for the given rootfs and hostname.
 * @param rootfs Path to the container root filesystem.
 * @param hostname Hostname for the container.
 */
NamespaceManager::NamespaceManager(std::filesystem::path rootfs, std::string hostname)
    : mount_ns_(std::move(rootfs)), uts_ns_(std::move(hostname)) {}

/**
 * @name NamespaceManager
 * @brief Construct a NamespaceManager with the hostname "coffin".
 * @param rootfs Path to the container root filesystem.
 */
NamespaceManager::NamespaceManager(std::filesystem::path rootfs) : NamespaceManager(std::move(rootfs), "coffin") {}

/**
 * @name setup
 * @brief Set up all namespaces in the correct order.
 *
 * Order: user -> PID -> IPC -> UTS -> cgroup -> network -> mount.
 * Mount is last because it needs other namespaces in place before
 * pivot_root. The first step that fails stops the setup, so that a container
 * never runs without its isolation.
 *
 * @throws coffin::CoffinException if any namespace cannot be set up.
 */
void NamespaceManager::setup() {
    // The user namespace is first: it gives a rootless process the privileges
    // that the other namespaces need.
    if (::unshare(CLONE_NEWUSER) != 0) {
        throw SystemException("unshare(CLONE_NEWUSER) failed", errno);
    }
    user_ns_.setup();
    pid_ns_.setup();
    ipc_ns_.setup();
    uts_ns_.setup();
    cgroup_ns_.setup();
    network_ns_.setup();
    mount_ns_.setup();

    is_set_up_ = true;
}

/**
 * @name addBindMount
 * @brief Add a bind mount to be set up during mount namespace setup.
 * @param mount The bind mount.
 */
void NamespaceManager::addBindMount(BindMount mount) { mount_ns_.addBindMount(std::move(mount)); }

/**
 * @name isSetUp
 * @brief Check whether setup() has been successfully called.
 * @return True if the namespace manager has completed setup.
 */
bool NamespaceManager::isSetUp() const noexcept { return is_set_up_; }

/**
 * @name userNamespace
 * @brief Access the user namespace.
 * @return Const reference to the UserNamespace.
 */
const UserNamespace& NamespaceManager::userNamespace() const noexcept { return user_ns_; }

/**
 * @name mountNamespace
 * @brief Access the mount namespace.
 * @return Const reference to the MountNamespace.
 */
const MountNamespace& NamespaceManager::mountNamespace() const noexcept { return mount_ns_; }

/**
 * @name pidNamespace
 * @brief Access the PID namespace.
 * @return Const reference to the PidNamespace.
 */
const PidNamespace& NamespaceManager::pidNamespace() const noexcept { return pid_ns_; }

/**
 * @name utsNamespace
 * @brief Access the UTS namespace.
 * @return Const reference to the UtsNamespace.
 */
const UtsNamespace& NamespaceManager::utsNamespace() const noexcept { return uts_ns_; }

}  // namespace coffin::ns

#endif  // __linux__
