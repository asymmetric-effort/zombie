/**
 * @file MountNamespace.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Mount namespace and root filesystem setup for containers.
 */

#ifndef COFFIN_NS_MOUNTNAMESPACE_H
#define COFFIN_NS_MOUNTNAMESPACE_H

#ifdef __linux__

#include <filesystem>
#include <string>
#include <vector>

namespace coffin::ns {

/**
 * @name BindMount
 * @brief Describes a bind mount from host to container.
 */
struct BindMount {
    /// @name source
    /// @brief Host path to bind.
    std::filesystem::path source;
    /// @name target
    /// @brief Container-relative target path.
    std::filesystem::path target;
    /// @name read_only
    /// @brief Whether to mount read-only.
    bool read_only = false;
};

/**
 * @name MountNamespace
 * @brief Creates a mount namespace and sets up the container root filesystem.
 *
 * Performs pivot_root to change the root filesystem, mounts /proc,
 * minimal /dev devices (null, zero, random, urandom), tmpfs for /tmp,
 * and any user-specified bind mounts.
 */
class MountNamespace {
public:
    /**
     * @name MountNamespace
     * @brief Construct a MountNamespace with the given rootfs path.
     * @param rootfs Path to the new root filesystem directory.
     */
    explicit MountNamespace(std::filesystem::path rootfs);

    /**
     * @name ~MountNamespace
     * @brief Destructor. Attempts to clean up mounts in reverse order.
     */
    ~MountNamespace();

    /// @name MountNamespace
    /// @brief Not copyable, because it removes its mounts at the end.
    MountNamespace(const MountNamespace&) = delete;

    /// @name operator=
    /// @brief Not copyable, because it removes its mounts at the end.
    MountNamespace& operator=(const MountNamespace&) = delete;

    /// @name MountNamespace
    /// @brief Not movable, because nothing needs to move it.
    MountNamespace(MountNamespace&&) = delete;

    /// @name operator=
    /// @brief Not movable, because nothing needs to move it.
    MountNamespace& operator=(MountNamespace&&) = delete;

    /**
     * @name addBindMount
     * @brief Add a bind mount to be set up when setup() is called.
     * @param mount The bind mount.
     */
    void addBindMount(BindMount mount);

    /**
     * @name setup
     * @brief Set up the mount namespace, pivot_root, and all mounts.
     *
     * Creates the mount namespace, binds the rootfs, performs pivot_root,
     * and mounts /proc, /dev devices, /tmp, and any bind mounts.
     *
     * @throws coffin::CoffinException on mount or pivot_root failure.
     */
    void setup();

    /**
     * @name rootfs
     * @brief Return the rootfs path.
     * @return Const reference to the rootfs path.
     */
    [[nodiscard]] const std::filesystem::path& rootfs() const noexcept;

    /**
     * @name isSetUp
     * @brief Check whether setup() has been successfully called.
     * @return True if the mount namespace has been set up.
     */
    [[nodiscard]] bool isSetUp() const noexcept;

    /**
     * @name mountProc
     * @brief Mount /proc inside the new root.
     * @param new_root The new root directory.
     * @throws coffin::CoffinException on failure.
     */
    static void mountProc(const std::filesystem::path& new_root);

    /**
     * @name mountDev
     * @brief Create minimal /dev with null, zero, random, urandom.
     * @param new_root The new root directory.
     * @throws coffin::CoffinException on failure.
     */
    static void mountDev(const std::filesystem::path& new_root);

    /**
     * @name mountTmp
     * @brief Mount tmpfs on /tmp inside the new root.
     * @param new_root The new root directory.
     * @throws coffin::CoffinException on failure.
     */
    static void mountTmp(const std::filesystem::path& new_root);

    /**
     * @name pivotRoot
     * @brief Perform pivot_root to switch the root filesystem.
     * @param new_root The new root directory.
     * @throws coffin::CoffinException on failure.
     */
    static void pivotRoot(const std::filesystem::path& new_root);

private:
    /// @name rootfs_
    /// @brief Path to the new root filesystem.
    std::filesystem::path rootfs_;
    /// @name bind_mounts_
    /// @brief Bind mounts to set up.
    std::vector<BindMount> bind_mounts_;
    /// @name mounted_paths_
    /// @brief Paths that have been mounted (for cleanup).
    std::vector<std::filesystem::path> mounted_paths_;
    /// @name is_set_up_
    /// @brief Whether setup() has been called.
    bool is_set_up_{false};
};

}  // namespace coffin::ns

#endif  // __linux__
#endif  // COFFIN_NS_MOUNTNAMESPACE_H
