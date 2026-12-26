/**
 * @file MountNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Mount namespace and root filesystem setup for containers.
 */

#ifdef __linux__

#include "coffin/ns/MountNamespace.h"
#include "coffin/common/exceptions/CoffinException.h"

#include <cerrno>
#include <cstring>
#include <sched.h>
#include <sys/mount.h>
#include <sys/stat.h>
#include <sys/syscall.h>
#include <unistd.h>
#include <utility>

namespace coffin::ns {

/**
 * @name MountNamespace
 * @brief Construct a MountNamespace with the given rootfs path.
 * @param rootfs Path to the new root filesystem directory.
 */
MountNamespace::MountNamespace(std::filesystem::path rootfs)
    : rootfs_(std::move(rootfs))
    , is_set_up_(false) {}

/**
 * @name ~MountNamespace
 * @brief Destructor. Attempts to clean up mounts in reverse order.
 */
MountNamespace::~MountNamespace() {
    // Unmount in reverse order, ignoring errors during cleanup.
    for (auto it = mounted_paths_.rbegin(); it != mounted_paths_.rend(); ++it) {
        ::umount2(it->c_str(), MNT_DETACH);
    }
}

/**
 * @name addBindMount
 * @brief Add a bind mount to be set up when setup() is called.
 * @param source Host path.
 * @param target Container-relative target path.
 * @param read_only Whether to mount read-only.
 */
void MountNamespace::addBindMount(const std::filesystem::path& source,
                                  const std::filesystem::path& target,
                                  bool read_only) {
    bind_mounts_.push_back({source, target, read_only});
}

/**
 * @name setup
 * @brief Set up the mount namespace, pivot_root, and all mounts.
 * @throws coffin::CoffinException on mount or pivot_root failure.
 */
void MountNamespace::setup() {
    // Without its own namespace, the process would change the mounts and the
    // root filesystem of the whole host.
    if (::unshare(CLONE_NEWNS) != 0) {
        throw CoffinException("unshare(CLONE_NEWNS) failed: " + std::string(std::strerror(errno)));
    }
    // Stop the propagation of mounts to and from the host.
    if (::mount(nullptr, "/", nullptr, MS_REC | MS_PRIVATE, nullptr) != 0) {
        throw CoffinException("failed to make the mounts private: " + std::string(std::strerror(errno)));
    }

    // Bind-mount rootfs onto itself so it becomes a mount point for pivot_root.
    if (::mount(rootfs_.c_str(), rootfs_.c_str(), nullptr, MS_BIND | MS_REC, nullptr) != 0) {
        throw CoffinException("failed to bind-mount rootfs: " + std::string(std::strerror(errno)));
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
    for (const auto& bm : bind_mounts_) {
        auto target_path = rootfs_ / bm.target.relative_path();
        std::filesystem::create_directories(target_path);

        unsigned long flags = MS_BIND | MS_REC;
        if (::mount(bm.source.c_str(), target_path.c_str(), nullptr, flags, nullptr) != 0) {
            throw CoffinException("failed to bind-mount " + bm.source.string()
                                + " to " + target_path.string() + ": "
                                + std::strerror(errno));
        }
        mounted_paths_.push_back(target_path);

        if (bm.read_only) {
            if (::mount(nullptr, target_path.c_str(), nullptr,
                        MS_BIND | MS_REMOUNT | MS_RDONLY | MS_REC, nullptr) != 0) {
                throw CoffinException("failed to remount read-only: " + target_path.string()
                                    + ": " + std::strerror(errno));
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
const std::filesystem::path& MountNamespace::rootfs() const noexcept {
    return rootfs_;
}

/**
 * @name isSetUp
 * @brief Check whether setup() has been successfully called.
 * @return True if the mount namespace has been set up.
 */
bool MountNamespace::isSetUp() const noexcept {
    return is_set_up_;
}

/**
 * @name mountProc
 * @brief Mount /proc inside the new root.
 * @param new_root The new root directory.
 * @throws coffin::CoffinException on failure.
 */
void MountNamespace::mountProc(const std::filesystem::path& new_root) {
    auto proc_path = new_root / "proc";
    std::filesystem::create_directories(proc_path);

    if (::mount("proc", proc_path.c_str(), "proc",
                MS_NOSUID | MS_NODEV | MS_NOEXEC, nullptr) != 0) {
        throw CoffinException("failed to mount /proc: " + std::string(std::strerror(errno)));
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
    if (::mount("tmpfs", dev_path.c_str(), "tmpfs",
                MS_NOSUID | MS_STRICTATIME, "mode=755,size=65536k") != 0) {
        throw CoffinException("failed to mount tmpfs on /dev: " + std::string(std::strerror(errno)));
    }

    // Create minimal device nodes by bind-mounting from host /dev.
    static const char* devices[] = {"null", "zero", "random", "urandom"};
    for (const char* dev : devices) {
        auto host_dev = std::filesystem::path("/dev") / dev;
        auto container_dev = dev_path / dev;

        // Create the target file for bind mount.
        {
            int fd = ::open(container_dev.c_str(), O_CREAT | O_WRONLY, 0666);
            if (fd >= 0) {
                ::close(fd);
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

    if (::mount("tmpfs", tmp_path.c_str(), "tmpfs",
                MS_NOSUID | MS_NODEV | MS_STRICTATIME, "mode=1777,size=65536k") != 0) {
        throw CoffinException("failed to mount tmpfs on /tmp: " + std::string(std::strerror(errno)));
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
        throw CoffinException("pivot_root failed: " + std::string(std::strerror(errno)));
    }

    // Change directory to new root.
    if (::chdir("/") != 0) {
        throw CoffinException("chdir to / after pivot_root failed: "
                            + std::string(std::strerror(errno)));
    }

    // Unmount the old root. If this fails, the container could still reach the
    // files of the host.
    if (::umount2("/.pivot_old", MNT_DETACH) != 0) {
        throw CoffinException("failed to unmount the old root: " + std::string(std::strerror(errno)));
    }

    // Remove only the empty directory. This must never be a recursive delete,
    // because the directory was the root of the host.
    if (::rmdir("/.pivot_old") != 0) {
        throw CoffinException("failed to remove /.pivot_old: " + std::string(std::strerror(errno)));
    }
}

} // namespace coffin::ns

#endif // __linux__
