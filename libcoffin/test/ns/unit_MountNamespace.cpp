/**
 * @file unit_MountNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include <stdlib.h>
#include <time.h>
#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/ns/MountNamespace.h"

#include <cerrno>
#include <cstdint>
#include <filesystem>
#include <functional>
#include <gtest/gtest.h>
#include <sched.h>
#include <sys/mount.h>
#include <sys/wait.h>
#include <unistd.h>

namespace {

/**
 * @name Outcome
 * @brief The result of a mount operation in a child process.
 */
enum class Outcome : std::uint8_t {
    Succeeded = 0,  ///< The operation returned.
    Failed = 1,     ///< The operation threw a CoffinException.
    Broken = 2,     ///< The child process could not do the test.
};

/**
 * @name runIsolated
 * @brief Run a mount operation in a child process with its own mount namespace.
 *
 * Without this, a test that runs as root would change the mounts and the root
 * filesystem of the whole system. If the child cannot get its own namespace, it
 * has no privilege to mount, so the operation cannot change the system.
 *
 * @param operation The operation to run.
 * @return The outcome of the operation.
 */
Outcome runIsolated(const std::function<void()>& operation) {
    const pid_t pid = ::fork();
    if (pid == 0) {
        if (::unshare(CLONE_NEWNS) == 0) {
            if (::mount(nullptr, "/", nullptr, MS_REC | MS_PRIVATE, nullptr) != 0) {
                ::_exit(static_cast<int>(Outcome::Broken));
            }
        } else if (errno != EPERM) {
            ::_exit(static_cast<int>(Outcome::Broken));
        }
        try {
            operation();
        } catch (const coffin::CoffinException&) {
            ::_exit(static_cast<int>(Outcome::Failed));
        }
        ::_exit(static_cast<int>(Outcome::Succeeded));
    }
    int status = 0;
    if (pid < 0 || ::waitpid(pid, &status, 0) != pid || !WIFEXITED(status)) {
        return Outcome::Broken;
    }
    return static_cast<Outcome>(WEXITSTATUS(status));
}

/**
 * @name expectedOutcome
 * @brief Return the outcome of a correct mount operation in this environment.
 * @return Succeeded if a child process can have its own mount namespace.
 */
Outcome expectedOutcome() {
    return runIsolated([] {
        if (::unshare(CLONE_NEWNS) != 0) {
            throw coffin::CoffinException("no privilege to mount");
        }
    });
}

}  // anonymous namespace

/**
 * @name unit_MountNamespace_Construction
 * @brief Verify that MountNamespace stores the rootfs path and starts not set up.
 */
TEST(MountNamespaceTest, unit_MountNamespace_Construction) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_rootfs";
    coffin::ns::MountNamespace const ns(rootfs);

    EXPECT_EQ(ns.rootfs(), rootfs);
    EXPECT_FALSE(ns.isSetUp());
}

/**
 * @name unit_MountNamespace_AddBindMount
 * @brief Verify that bind mounts can be added before setup.
 */
TEST(MountNamespaceTest, unit_MountNamespace_AddBindMount) {
    auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_rootfs2";
    coffin::ns::MountNamespace ns(rootfs);

    // Should not throw.
    EXPECT_NO_THROW(ns.addBindMount({.source = "/tmp", .target = "/mnt/host_tmp", .read_only = true}));
    EXPECT_NO_THROW(ns.addBindMount({.source = "/var", .target = "/mnt/host_var", .read_only = false}));
}

/**
 * @name unit_MountNamespace_Setup
 * @brief Verify that setup() succeeds with privileges and throws without them.
 */
TEST(MountNamespaceTest, unit_MountNamespace_Setup) {
    const auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_rootfs3";
    std::filesystem::create_directories(rootfs);

    const Outcome outcome = runIsolated([&rootfs] {
        coffin::ns::MountNamespace ns(rootfs);
        ns.setup();
        if (!ns.isSetUp()) {
            ::_exit(static_cast<int>(Outcome::Broken));
        }
    });
    EXPECT_EQ(outcome, expectedOutcome());

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_MountProc
 * @brief Verify that mountProc() succeeds with privileges and throws without them.
 */
TEST(MountNamespaceTest, unit_MountNamespace_MountProc) {
    const auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_proc";
    std::filesystem::create_directories(rootfs);

    const Outcome outcome = runIsolated([&rootfs] { coffin::ns::MountNamespace::mountProc(rootfs); });
    EXPECT_EQ(outcome, expectedOutcome());

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_MountDev
 * @brief Verify that mountDev() succeeds with privileges and throws without them.
 */
TEST(MountNamespaceTest, unit_MountNamespace_MountDev) {
    const auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_dev";
    std::filesystem::create_directories(rootfs);

    const Outcome outcome = runIsolated([&rootfs] { coffin::ns::MountNamespace::mountDev(rootfs); });
    EXPECT_EQ(outcome, expectedOutcome());

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_MountTmp
 * @brief Verify that mountTmp() succeeds with privileges and throws without them.
 */
TEST(MountNamespaceTest, unit_MountNamespace_MountTmp) {
    const auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_mount_tmp";
    std::filesystem::create_directories(rootfs);

    const Outcome outcome = runIsolated([&rootfs] { coffin::ns::MountNamespace::mountTmp(rootfs); });
    EXPECT_EQ(outcome, expectedOutcome());

    std::filesystem::remove_all(rootfs);
}

/**
 * @name unit_MountNamespace_PivotRootNeedsMountPoint
 * @brief Verify that pivotRoot() throws if the new root is not a mount point.
 */
TEST(MountNamespaceTest, unit_MountNamespace_PivotRootNeedsMountPoint) {
    const auto rootfs = std::filesystem::temp_directory_path() / "coffin_test_pivot";
    std::filesystem::create_directories(rootfs);

    const Outcome outcome = runIsolated([&rootfs] { coffin::ns::MountNamespace::pivotRoot(rootfs); });
    EXPECT_EQ(outcome, Outcome::Failed);

    std::filesystem::remove_all(rootfs);
}

#endif  // __linux__
