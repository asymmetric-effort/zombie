/**
 * @file UserNamespace.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief User namespace creation for rootless containers.
 */

#ifndef COFFIN_NS_USERNAMESPACE_H
#define COFFIN_NS_USERNAMESPACE_H

#ifdef __linux__

#include <sys/types.h>

namespace coffin::ns {

/**
 * @name UserNamespace
 * @brief Creates a user namespace and writes UID/GID mappings.
 *
 * Maps container root (UID/GID 0) to the current host user, enabling
 * rootless container operation. After unshare(CLONE_NEWUSER), the caller
 * writes /proc/<pid>/uid_map and gid_map to establish the mapping.
 */
class UserNamespace {
public:
    /**
     * @name UserNamespace
     * @brief Construct a UserNamespace mapper for the given process.
     * @param pid The process ID whose namespace mappings to write. Use 0 for self.
     */
    explicit UserNamespace(pid_t pid = 0);

    /**
     * @name ~UserNamespace
     * @brief Default destructor.
     */
    ~UserNamespace() = default;

    UserNamespace(const UserNamespace&) = delete;
    UserNamespace& operator=(const UserNamespace&) = delete;
    UserNamespace(UserNamespace&&) = default;
    UserNamespace& operator=(UserNamespace&&) = default;

    /**
     * @name setup
     * @brief Write UID and GID mappings for the user namespace.
     *
     * Maps container UID 0 to the host user's real UID, and container
     * GID 0 to the host user's real GID. Writes "deny" to setgroups
     * before writing gid_map (required by the kernel).
     *
     * @throws coffin::CoffinException on failure to write mappings.
     */
    void setup();

    /**
     * @name hostUid
     * @brief Return the host UID that container root maps to.
     * @return The host UID.
     */
    [[nodiscard]] uid_t hostUid() const noexcept;

    /**
     * @name hostGid
     * @brief Return the host GID that container root maps to.
     * @return The host GID.
     */
    [[nodiscard]] gid_t hostGid() const noexcept;

    /**
     * @name writeUidMap
     * @brief Write the uid_map file for the target process.
     * @param container_uid The UID inside the container.
     * @param host_uid The UID on the host.
     * @param range The number of UIDs to map.
     * @throws coffin::CoffinException on write failure.
     */
    static void writeUidMap(pid_t pid, uid_t container_uid, uid_t host_uid, int range);

    /**
     * @name writeGidMap
     * @brief Write the gid_map file for the target process.
     * @param container_gid The GID inside the container.
     * @param host_gid The GID on the host.
     * @param range The number of GIDs to map.
     * @throws coffin::CoffinException on write failure.
     */
    static void writeGidMap(pid_t pid, gid_t container_gid, gid_t host_gid, int range);

    /**
     * @name denySetgroups
     * @brief Write "deny" to /proc/<pid>/setgroups.
     * @param pid Target process ID.
     * @throws coffin::CoffinException on write failure.
     */
    static void denySetgroups(pid_t pid);

private:
    pid_t pid_;     ///< Target process ID (0 means self).
    uid_t host_uid_; ///< Host user's real UID.
    gid_t host_gid_; ///< Host user's real GID.
};

} // namespace coffin::ns

#endif // __linux__
#endif // COFFIN_NS_USERNAMESPACE_H
