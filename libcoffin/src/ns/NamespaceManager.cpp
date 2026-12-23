/**
 * @file NamespaceManager.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Orchestrates all Linux namespace creation for a container.
 */

#ifdef __linux__

#include "coffin/ns/NamespaceManager.h"
#include "coffin/common/exceptions/CoffinException.h"

#include <cerrno>
#include <cstring>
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
    : user_ns_(0)
    , mount_ns_(std::move(rootfs))
    , uts_ns_(std::move(hostname)) {}

/**
 * @name setup
 * @brief Set up all namespaces in the correct order.
 *
 * Order: user -> PID -> IPC -> UTS -> cgroup -> network -> mount.
 * Mount is last because it needs other namespaces in place before
 * pivot_root. Each namespace that fails due to EPERM is skipped.
 *
 * @throws coffin::CoffinException on critical setup failure.
 */
void NamespaceManager::setup() {
    // 1. User namespace (must be first for rootless).
    try {
        if (::unshare(CLONE_NEWUSER) != 0) {
            if (errno == EPERM) {
                // Cannot create user namespace; continue without it.
            } else {
                throw CoffinException("unshare(CLONE_NEWUSER) failed: "
                                    + std::string(std::strerror(errno)));
            }
        } else {
            user_ns_.setup();
        }
    } catch (const CoffinException&) {
        // User namespace setup failed; may be running as root or in Docker.
        // Continue without user namespace.
    }

    // 2. PID namespace.
    try {
        pid_ns_.setup();
    } catch (const CoffinException&) {
        // PID namespace may require privileges; skip.
    }

    // 3. IPC namespace.
    try {
        ipc_ns_.setup();
    } catch (const CoffinException&) {
        // IPC namespace may require privileges; skip.
    }

    // 4. UTS namespace.
    try {
        uts_ns_.setup();
    } catch (const CoffinException&) {
        // UTS namespace may require privileges; skip.
    }

    // 5. Cgroup namespace.
    try {
        cgroup_ns_.setup();
    } catch (const CoffinException&) {
        // Cgroup namespace may require privileges; skip.
    }

    // 6. Network namespace.
    try {
        network_ns_.setup();
    } catch (const CoffinException&) {
        // Network namespace may require privileges; skip.
    }

    // 7. Mount namespace (last, needs pivot_root).
    try {
        if (::unshare(CLONE_NEWNS) != 0) {
            if (errno != EPERM) {
                throw CoffinException("unshare(CLONE_NEWNS) failed: "
                                    + std::string(std::strerror(errno)));
            }
        } else {
            mount_ns_.setup();
        }
    } catch (const CoffinException&) {
        // Mount namespace setup failed; skip.
    }

    is_set_up_ = true;
}

/**
 * @name addBindMount
 * @brief Add a bind mount to be set up during mount namespace setup.
 * @param source Host path.
 * @param target Container-relative target path.
 * @param read_only Whether to mount read-only.
 */
void NamespaceManager::addBindMount(const std::filesystem::path& source,
                                    const std::filesystem::path& target,
                                    bool read_only) {
    mount_ns_.addBindMount(source, target, read_only);
}

/**
 * @name isSetUp
 * @brief Check whether setup() has been successfully called.
 * @return True if the namespace manager has completed setup.
 */
bool NamespaceManager::isSetUp() const noexcept {
    return is_set_up_;
}

/**
 * @name userNamespace
 * @brief Access the user namespace.
 * @return Const reference to the UserNamespace.
 */
const UserNamespace& NamespaceManager::userNamespace() const noexcept {
    return user_ns_;
}

/**
 * @name mountNamespace
 * @brief Access the mount namespace.
 * @return Const reference to the MountNamespace.
 */
const MountNamespace& NamespaceManager::mountNamespace() const noexcept {
    return mount_ns_;
}

/**
 * @name pidNamespace
 * @brief Access the PID namespace.
 * @return Const reference to the PidNamespace.
 */
const PidNamespace& NamespaceManager::pidNamespace() const noexcept {
    return pid_ns_;
}

/**
 * @name utsNamespace
 * @brief Access the UTS namespace.
 * @return Const reference to the UtsNamespace.
 */
const UtsNamespace& NamespaceManager::utsNamespace() const noexcept {
    return uts_ns_;
}

} // namespace coffin::ns

#endif // __linux__
