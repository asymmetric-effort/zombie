/**
 * @file MountNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Mount namespace and root filesystem setup for containers.
 */

#include <fcntl.h>
#include <filesystem>
#include <string>
#ifdef __linux__

#include "coffin/common/exceptions/SystemException.h"
#include "coffin/ns/MountNamespace.h"

#include <array>
#include <cerrno>
#include <ranges>
#include <sched.h>
#include <sys/mount.h>
#include <sys/syscall.h>
#include <unistd.h>
#include <utility>

namespace coffin::ns {

namespace {

/// @brief Mode of the files on which the devices of the host are mounted.
constexpr mode_t kDeviceFileMode = 0666;

}  // namespace

/**
 * @name MountNamespace
 * @brief Construct a MountNamespace with the given rootfs path.
 * @param rootfs Path to the new root filesystem directory.
 */
MountNamespace::MountNamespace(std::filesystem::path rootfs) : rootfs_(std::move(rootfs)) {}

/**
 * @name ~MountNamespace
 * @brief Destructor. Attempts to clean up mounts in reverse order.
 */
MountNamespace::~MountNamespace() {
    // Unmount in reverse order, ignoring errors during cleanup.
    for (auto& mounted_path : std::ranges::reverse_view(mounted_paths_)) {
        ::umount2(mounted_path.c_str(), MNT_DETACH);
    }
}

/**
 * @name addBindMount
 * @brief Add a bind mount to be set up when setup() is called.
 * @param mount The bind mount.
 */
void MountNamespace::addBindMount(BindMount mount) { bind_mounts_.push_back(std::move(mount)); }

/**
 * @name setup
 * @brief Set up the mount namespace, pivot_root, and all mounts.
 * @throws coffin::CoffinException on mount or pivot_root failure.
 */
void MountNamespace::setup() {
    // Without its own namespace, the process would change the mounts and the
    // root filesystem of the whole host.
    if (::unshare(CLONE_NEWNS) != 0) {
        throw SystemException("unshare(CLONE_NEWNS) failed", errno);
    }
    // Stop the propagation of mounts to and from the host.
    if (::mount(nullptr, "/", nullptr, MS_REC | MS_PRIVATE, nullptr) != 0) {
        throw SystemException("failed to make the mounts private", errno);
    }

    // Bind-mount rootfs onto itself so it becomes a mount point for pivot_root.
    if (::mount(rootfs_.c_str(), rootfs_.c_str(), nullptr, MS_BIND | MS_REC, nullptr) != 0) {
        throw SystemException("failed to bind-mount rootfs", errno);
    }
    mounted_paths_.push_back(rootfs_);

    // Mount /proc inside the new root.
    mountProc(rootfs_);
    mounted_paths_.push_back(rootfs_ / "proc");

    // Create minimal /dev.
    mountDev(rootfs_);
    mounted_paths_.push_back(rootfs_ / "dev");

    // Mount tmpfs on /tmp.
    mountTmp(rootfs_);
    mounted_paths_.push_back(rootfs_ / "tmp");

    // Set up user-specified bind mounts.
    for (const auto& bind_mount : bind_mounts_) {
        auto target_path = rootfs_ / bind_mount.target.relative_path();
        std::filesystem::create_directories(target_path);

        if (::mount(bind_mount.source.c_str(), target_path.c_str(), nullptr, MS_BIND | MS_REC, nullptr) != 0) {
            throw SystemException("failed to bind-mount " + bind_mount.source.string() + " to " + target_path.string(),
                                  errno);
        }
        mounted_paths_.push_back(target_path);

        if (bind_mount.read_only) {
            if (::mount(nullptr, target_path.c_str(), nullptr, MS_BIND | MS_REMOUNT | MS_RDONLY | MS_REC, nullptr) !=
                0) {
                throw SystemException("failed to remount read-only: " + target_path.string(), errno);
            }
        }
    }

    // Perform pivot_root.
    pivotRoot(rootfs_);

    is_set_up_ = true;
}

/**
 * @name rootfs
 * @brief Return the rootfs path.
 * @return Const reference to the rootfs path.
 */
const std::filesystem::path& MountNamespace::rootfs() const noexcept { return rootfs_; }

/**
 * @name isSetUp
 * @brief Check whether setup() has been successfully called.
 * @return True if the mount namespace has been set up.
 */
bool MountNamespace::isSetUp() const noexcept { return is_set_up_; }

/**
 * @name mountProc
 * @brief Mount /proc inside the new root.
 * @param new_root The new root directory.
 * @throws coffin::CoffinException on failure.
 */
void MountNamespace::mountProc(const std::filesystem::path& new_root) {
    auto proc_path = new_root / "proc";
    std::filesystem::create_directories(proc_path);

    if (::mount("proc", proc_path.c_str(), "proc", MS_NOSUID | MS_NODEV | MS_NOEXEC, nullptr) != 0) {
        throw SystemException("failed to mount /proc", errno);
    }
}

/**
 * @name mountDev
 * @brief Create minimal /dev with null, zero, random, urandom.
 * @param new_root The new root directory.
 * @throws coffin::CoffinException on failure.
 */
void MountNamespace::mountDev(const std::filesystem::path& new_root) {
    auto dev_path = new_root / "dev";
    std::filesystem::create_directories(dev_path);

    // Mount tmpfs on /dev.
    if (::mount("tmpfs", dev_path.c_str(), "tmpfs", MS_NOSUID | MS_STRICTATIME, "mode=755,size=65536k") != 0) {
        throw SystemException("failed to mount tmpfs on /dev", errno);
    }

    // Create minimal device nodes by bind-mounting from host /dev.
    static constexpr std::array<const char*, 4> devices = {"null", "zero", "random", "urandom"};
    for (const char* dev : devices) {
        auto host_dev = std::filesystem::path("/dev") / dev;
        auto container_dev = dev_path / dev;

        // Create the target file for bind mount.
        {
            int const descriptor = ::open(container_dev.c_str(), O_CREAT | O_WRONLY | O_CLOEXEC, kDeviceFileMode);
            if (descriptor >= 0) {
                ::close(descriptor);
            }
        }

        if (::mount(host_dev.c_str(), container_dev.c_str(), nullptr, MS_BIND, nullptr) != 0) {
            // Non-fatal: some devices may not be available in Docker.
        }
    }
}

/**
 * @name mountTmp
 * @brief Mount tmpfs on /tmp inside the new root.
 * @param new_root The new root directory.
 * @throws coffin::CoffinException on failure.
 */
void MountNamespace::mountTmp(const std::filesystem::path& new_root) {
    auto tmp_path = new_root / "tmp";
    std::filesystem::create_directories(tmp_path);

    if (::mount("tmpfs", tmp_path.c_str(), "tmpfs", MS_NOSUID | MS_NODEV | MS_STRICTATIME, "mode=1777,size=65536k") !=
        0) {
        throw SystemException("failed to mount tmpfs on /tmp", errno);
    }
}

/**
 * @name pivotRoot
 * @brief Perform pivot_root to switch the root filesystem.
 * @param new_root The new root directory.
 * @throws coffin::CoffinException on failure.
 */
void MountNamespace::pivotRoot(const std::filesystem::path& new_root) {
    // Create the put_old directory inside new_root.
    auto put_old = new_root / ".pivot_old";
    std::filesystem::create_directories(put_old);

    // pivot_root(new_root, put_old).
    if (::syscall(SYS_pivot_root, new_root.c_str(), put_old.c_str()) != 0) {
        throw SystemException("pivot_root failed", errno);
    }

    // Change directory to new root.
    if (::chdir("/") != 0) {
        throw SystemException("chdir to / after pivot_root failed", errno);
    }

    // Unmount the old root. If this fails, the container could still reach the
    // files of the host.
    if (::umount2("/.pivot_old", MNT_DETACH) != 0) {
        throw SystemException("failed to unmount the old root", errno);
    }

    // Remove only the empty directory. This must never be a recursive delete,
    // because the directory was the root of the host.
    if (::rmdir("/.pivot_old") != 0) {
        throw SystemException("failed to remove /.pivot_old", errno);
    }
}

}  // namespace coffin::ns

#endif  // __linux__
