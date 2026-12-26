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

#include <string>
#ifdef __linux__

#include "coffin/coffin.h"
#include "coffin/container/ContainerManager.h"
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <array>
#include <cerrno>
#include <csignal>
#include <cstddef>
#include <filesystem>
#include <fstream>
#include <sched.h>

namespace {

/// @brief Number of containers to create at the same time.
constexpr int kContainerCount = 5;

/// @brief Size in bytes of the buffer for the state of a container.
constexpr std::size_t kStateSize = 256;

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

    int const code = coffin_create("nested-outer-1", dir.path().c_str());
    ASSERT_EQ(code, COFFIN_OK);

    std::array<char, kStateSize> buf{};
    ASSERT_EQ(coffin_state("nested-outer-1", buf.data(), buf.size()), COFFIN_OK);
    EXPECT_STREQ(buf.data(), "created");

    ASSERT_EQ(coffin_start("nested-outer-1"), COFFIN_OK);
    ASSERT_EQ(coffin_state("nested-outer-1", buf.data(), buf.size()), COFFIN_OK);
    EXPECT_STREQ(buf.data(), "running");

    ASSERT_EQ(coffin_delete("nested-outer-1", 1), COFFIN_OK);
}

/**
 * @name e2e_NestedContainers_InnerContainerInChildProcess
 * @brief Create an inner container inside a child process simulating a nested scenario.
 */
TEST_F(E2eNestedContainersTest, e2e_NestedContainers_InnerContainerInChildProcess) {
    TempBundleDir const dir("inner_child");
    auto bundle_path = dir.path().string();

    const int exit_code = coffin::test::runInChild([&]() -> int {
        // Attempt to enter a new user namespace (simulating nested container env).
        bool const in_namespace = (::unshare(CLONE_NEWUSER) == 0);
        if (!in_namespace && errno == EPERM) {
            // Cannot create namespace - still test the ContainerManager in child.
        }

        coffin::container::ContainerManager mgr;

        // Create inner container.
        mgr.create("inner-1", bundle_path);
        if (mgr.state("inner-1") != "created") {
            return 1;
        }

        // Start inner container.
        mgr.start("inner-1");
        if (mgr.state("inner-1") != "running") {
            return 2;
        }

        // Kill inner container.
        mgr.kill("inner-1", SIGTERM);
        if (mgr.state("inner-1") != "stopped") {
            return 3;
        }

        // Delete inner container.
        mgr.remove("inner-1", false);
        if (!mgr.list().empty()) {
            return 4;
        }

        return 0;
    });
    EXPECT_EQ(exit_code, 0) << "Inner container lifecycle in child failed";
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
    const int exit_code = coffin::test::runInChild([&]() -> int {
        (void)::unshare(CLONE_NEWUSER);

        coffin::container::ContainerManager mgr;
        mgr.create("inner-seq", inner_path);
        mgr.start("inner-seq");

        if (mgr.state("inner-seq") != "running") {
            return 1;
        }

        // Delete inner container.
        mgr.remove("inner-seq", true);

        if (!mgr.list().empty()) {
            return 2;
        }
        return 0;
    });
    EXPECT_EQ(exit_code, 0);

    // Delete outer container.
    ASSERT_EQ(coffin_delete("nested-seq-outer", 1), COFFIN_OK);

    // Verify outer is gone.
    std::array<char, kStateSize> buf{};
    EXPECT_NE(coffin_state("nested-seq-outer", buf.data(), buf.size()), COFFIN_OK);
}

/**
 * @name e2e_NestedContainers_NoResourceLeaks
 * @brief Verify no containers remain after creating and deleting nested containers.
 */
TEST_F(E2eNestedContainersTest, e2e_NestedContainers_NoResourceLeaks) {
    TempBundleDir const dir("leak_check");
    auto bundle_path = dir.path().string();

    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::container::ContainerManager mgr;

        // Create multiple containers.
        for (int i = 0; i < kContainerCount; ++i) {
            mgr.create("leak-" + std::to_string(i), bundle_path);
            mgr.start("leak-" + std::to_string(i));
        }

        // Verify all exist.
        if (mgr.list().size() != kContainerCount) {
            return 1;
        }

        // Force-delete all.
        for (int i = 0; i < kContainerCount; ++i) {
            mgr.remove("leak-" + std::to_string(i), true);
        }

        // Verify empty.
        if (!mgr.list().empty()) {
            return 2;
        }

        return 0;
    });
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_NestedContainers_NamespaceNestedAttempt
 * @brief Attempt full namespace-based nesting (skip if blocked by Docker).
 */
TEST_F(E2eNestedContainersTest, e2e_NestedContainers_NamespaceNestedAttempt) {
    TempBundleDir const dir("ns_nested");
    auto bundle_path = dir.path().string();

    const int exit_code = coffin::test::runInChild([&]() -> int {
        // Try to create user + PID namespaces for real nesting.
        if (::unshare(CLONE_NEWUSER | CLONE_NEWPID) != 0) {
            // Cannot create namespaces - report as skip.
            return coffin::test::kNotPermitted;
        }

        // Inside new namespace, run container manager.
        coffin::container::ContainerManager mgr;
        mgr.create("ns-inner", bundle_path);
        mgr.start("ns-inner");
        mgr.remove("ns-inner", true);

        return 0;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (namespace nesting blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

#endif  // __linux__
