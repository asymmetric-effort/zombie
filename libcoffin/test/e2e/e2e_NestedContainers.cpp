/**
 * @file e2e_NestedContainers.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief End-to-end tests for nested container (container-inside-container) scenarios.
 *
 * Tests creating outer and inner containers through the C interface,
 * verifying lifecycle operations work in a nested context, and ensuring
 * no resource leaks. Namespace operations that are blocked by Docker's
 * seccomp profile are detected and skipped.
 */

#include <stdlib.h>
#include <string>
#include <time.h>
#ifdef __linux__

#include "coffin/coffin.h"
#include "coffin/container/ContainerManager.h"

#include <cerrno>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <gtest/gtest.h>
#include <sched.h>
#include <sys/wait.h>
#include <unistd.h>

namespace {

/**
 * @name TempBundleDir
 * @brief RAII helper that creates and cleans up a temporary OCI bundle directory.
 */
class TempBundleDir {
public:
    explicit TempBundleDir(const std::string& suffix)
        : path_(std::filesystem::temp_directory_path() / ("coffin_e2e_nested_" + suffix)) {
        std::filesystem::remove_all(path_);
        std::filesystem::create_directories(path_);
        std::ofstream(path_ / "config.json") << "{}";
        std::filesystem::create_directories(path_ / "rootfs");
    }

    ~TempBundleDir() { std::filesystem::remove_all(path_); }

    TempBundleDir(const TempBundleDir&) = delete;
    TempBundleDir& operator=(const TempBundleDir&) = delete;
    TempBundleDir(TempBundleDir&&) = delete;
    TempBundleDir& operator=(TempBundleDir&&) = delete;

    [[nodiscard]] const std::filesystem::path& path() const noexcept { return path_; }

private:
    std::filesystem::path path_;
};

}  // anonymous namespace

/**
 * @name E2eNestedContainersTest
 * @brief Test fixture for nested container end-to-end tests.
 */
class E2eNestedContainersTest : public ::testing::Test {};

/**
 * @name e2e_NestedContainers_OuterContainerLifecycle
 * @brief Create an outer container via the C interface and verify its lifecycle.
 */
TEST_F(E2eNestedContainersTest, e2e_NestedContainers_OuterContainerLifecycle) {
    TempBundleDir const dir("outer_lc");

    int const rc = coffin_create("nested-outer-1", dir.path().c_str());
    ASSERT_EQ(rc, COFFIN_OK);

    char buf[256] = {};
    ASSERT_EQ(coffin_state("nested-outer-1", buf, sizeof(buf)), COFFIN_OK);
    EXPECT_STREQ(buf, "created");

    ASSERT_EQ(coffin_start("nested-outer-1"), COFFIN_OK);
    ASSERT_EQ(coffin_state("nested-outer-1", buf, sizeof(buf)), COFFIN_OK);
    EXPECT_STREQ(buf, "running");

    ASSERT_EQ(coffin_delete("nested-outer-1", 1), COFFIN_OK);
}

/**
 * @name e2e_NestedContainers_InnerContainerInChildProcess
 * @brief Create an inner container inside a child process simulating a nested scenario.
 */
TEST_F(E2eNestedContainersTest, e2e_NestedContainers_InnerContainerInChildProcess) {
    TempBundleDir const dir("inner_child");
    auto bundle_path = dir.path().string();

    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0) << "fork failed: " << std::strerror(errno);

    if (pid == 0) {
        // Attempt to enter a new user namespace (simulating nested container env).
        bool const in_namespace = (::unshare(CLONE_NEWUSER) == 0);
        if (!in_namespace && errno == EPERM) {
            // Cannot create namespace - still test the ContainerManager in child.
        }

        coffin::container::ContainerManager mgr;

        // Create inner container.
        mgr.create("inner-1", bundle_path);
        if (mgr.state("inner-1") != "created") {
            ::_exit(1);
        }

        // Start inner container.
        mgr.start("inner-1");
        if (mgr.state("inner-1") != "running") {
            ::_exit(2);
        }

        // Kill inner container.
        mgr.kill("inner-1", 15);
        if (mgr.state("inner-1") != "stopped") {
            ::_exit(3);
        }

        // Delete inner container.
        mgr.remove("inner-1", false);
        if (!mgr.list().empty()) {
            ::_exit(4);
        }

        ::_exit(0);
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));
    EXPECT_EQ(WEXITSTATUS(status), 0) << "Inner container lifecycle in child failed";
}

/**
 * @name e2e_NestedContainers_InnerOuterSequence
 * @brief Create outer container, then inner container in child, delete both.
 */
TEST_F(E2eNestedContainersTest, e2e_NestedContainers_InnerOuterSequence) {
    TempBundleDir const outer_dir("seq_outer");
    TempBundleDir const inner_dir("seq_inner");
    auto inner_path = inner_dir.path().string();

    // Create outer container.
    ASSERT_EQ(coffin_create("nested-seq-outer", outer_dir.path().c_str()), COFFIN_OK);
    ASSERT_EQ(coffin_start("nested-seq-outer"), COFFIN_OK);

    // Create inner container in child process.
    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        (void)::unshare(CLONE_NEWUSER);

        coffin::container::ContainerManager mgr;
        mgr.create("inner-seq", inner_path);
        mgr.start("inner-seq");

        if (mgr.state("inner-seq") != "running") {
            ::_exit(1);
        }

        // Delete inner container.
        mgr.remove("inner-seq", true);

        if (!mgr.list().empty()) {
            ::_exit(2);
        }
        ::_exit(0);
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));
    EXPECT_EQ(WEXITSTATUS(status), 0);

    // Delete outer container.
    ASSERT_EQ(coffin_delete("nested-seq-outer", 1), COFFIN_OK);

    // Verify outer is gone.
    char buf[256] = {};
    EXPECT_NE(coffin_state("nested-seq-outer", buf, sizeof(buf)), COFFIN_OK);
}

/**
 * @name e2e_NestedContainers_NoResourceLeaks
 * @brief Verify no containers remain after creating and deleting nested containers.
 */
TEST_F(E2eNestedContainersTest, e2e_NestedContainers_NoResourceLeaks) {
    TempBundleDir const dir("leak_check");
    auto bundle_path = dir.path().string();

    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        coffin::container::ContainerManager mgr;

        // Create multiple containers.
        for (int i = 0; i < 5; ++i) {
            mgr.create("leak-" + std::to_string(i), bundle_path);
            mgr.start("leak-" + std::to_string(i));
        }

        // Verify all exist.
        if (mgr.list().size() != 5) {
            ::_exit(1);
        }

        // Force-delete all.
        for (int i = 0; i < 5; ++i) {
            mgr.remove("leak-" + std::to_string(i), true);
        }

        // Verify empty.
        if (!mgr.list().empty()) {
            ::_exit(2);
        }

        ::_exit(0);
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));
    EXPECT_EQ(WEXITSTATUS(status), 0);
}

/**
 * @name e2e_NestedContainers_NamespaceNestedAttempt
 * @brief Attempt full namespace-based nesting (skip if blocked by Docker).
 */
TEST_F(E2eNestedContainersTest, e2e_NestedContainers_NamespaceNestedAttempt) {
    TempBundleDir const dir("ns_nested");
    auto bundle_path = dir.path().string();

    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        // Try to create user + PID namespaces for real nesting.
        if (::unshare(CLONE_NEWUSER | CLONE_NEWPID) != 0) {
            // Cannot create namespaces - report as skip.
            ::_exit(77);
        }

        // Inside new namespace, run container manager.
        coffin::container::ContainerManager mgr;
        mgr.create("ns-inner", bundle_path);
        mgr.start("ns-inner");
        mgr.remove("ns-inner", true);

        ::_exit(0);
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (namespace nesting blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

#endif  // __linux__
