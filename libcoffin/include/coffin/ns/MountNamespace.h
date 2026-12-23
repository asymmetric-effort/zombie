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
    std::filesystem::path source;   ///< Host path to bind.
    std::filesystem::path target;   ///< Container-relative target path.
    bool read_only;                 ///< Whether to mount read-only.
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

    MountNamespace(const MountNamespace&) = delete;
    MountNamespace& operator=(const MountNamespace&) = delete;
    MountNamespace(MountNamespace&&) = default;
    MountNamespace& operator=(MountNamespace&&) = default;

    /**
     * @name addBindMount
     * @brief Add a bind mount to be set up when setup() is called.
     * @param source Host path.
     * @param target Container-relative target path.
     * @param read_only Whether to mount read-only.
     */
    void addBindMount(const std::filesystem::path& source,
                      const std::filesystem::path& target,
                      bool read_only = false);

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
    std::filesystem::path rootfs_;          ///< Path to the new root filesystem.
    std::vector<BindMount> bind_mounts_;    ///< Bind mounts to set up.
    std::vector<std::filesystem::path> mounted_paths_; ///< Paths that have been mounted (for cleanup).
    bool is_set_up_;                        ///< Whether setup() has been called.
};

} // namespace coffin::ns

#endif // __linux__
#endif // COFFIN_NS_MOUNTNAMESPACE_H
