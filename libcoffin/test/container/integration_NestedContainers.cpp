/**
 * @file integration_NestedContainers.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Integration test verifying that ContainerManager operates correctly
 *        when called from within a container's namespace context.
 *
 * The key insight is that libcoffin already works inside a namespace. This
 * test verifies that all lifecycle operations (create, start, state, list,
 * kill, delete) function correctly when a ContainerManager is instantiated
 * inside a child process that has entered new namespaces (simulating a
 * nested container scenario).
 */

#include <functional>
#include <string>
#ifdef __linux__

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/container/ContainerManager.h"
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <csignal>
#include <filesystem>
#include <fstream>
#include <sched.h>

namespace {

/// @brief Result if containers remain after the test removed all of them.
constexpr int kNotEmpty = 5;

/**
 * @name TempBundleDir
 * @brief RAII helper that creates and cleans up a temporary OCI bundle directory.
 */
class TempBundleDir {
public:
    explicit TempBundleDir(const std::string& suffix)
        : path_(std::filesystem::temp_directory_path() / ("coffin_nested_" + suffix)) {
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

/**
 * @name runNested
 * @brief Run a function in a child process, in a new user namespace if the
 *        system permits one.
 * @param body The function to run.
 * @return The exit code of the child process.
 */
int runNested(const std::function<int()>& body) {
    return coffin::test::runInChild([&body] {
        (void)::unshare(CLONE_NEWUSER);
        return body();
    });
}

/**
 * @name throws
 * @brief Check whether an operation reports an error.
 * @param operation The operation to run.
 * @return True if the operation throws a CoffinException.
 */
bool throws(const std::function<void()>& operation) {
    try {
        operation();
    } catch (const coffin::CoffinException&) {
        return true;
    }
    return false;
}

}  // anonymous namespace

/**
 * @name integration_NestedContainers_LifecycleInChild
 * @brief Verify that a ContainerManager created inside a child process
 *        (simulating a nested container) supports create, start, state,
 *        list, kill, and delete operations.
 */
TEST(NestedContainersTest, integration_NestedContainers_LifecycleInChild) {
    TempBundleDir const dir("lifecycle");

    auto bundle_path = dir.path().string();

    int const code = runNested([&bundle_path]() -> int {
        coffin::container::ContainerManager mgr;

        // Create.
        mgr.create("nested-1", bundle_path);

        // State should be "created".
        if (mgr.state("nested-1") != "created") {
            return 1;
        }

        // List should contain the container.
        auto ids = mgr.list();
        if (ids.size() != 1 || ids[0] != "nested-1") {
            return 2;
        }

        // Start.
        mgr.start("nested-1");

        // State should be "running".
        if (mgr.state("nested-1") != "running") {
            return 3;
        }

        // Kill.
        mgr.kill("nested-1", SIGTERM);

        // State should be "stopped".
        if (mgr.state("nested-1") != "stopped") {
            return 4;
        }

        // Delete.
        mgr.remove("nested-1", false);

        // List should be empty now.
        if (!mgr.list().empty()) {
            return kNotEmpty;
        }

        return 0;
    });

    EXPECT_EQ(code, 0) << "Nested container lifecycle failed with code " << code;
}

/**
 * @name integration_NestedContainers_MultipleContainersInChild
 * @brief Verify that multiple containers can be managed inside a child process.
 */
TEST(NestedContainersTest, integration_NestedContainers_MultipleContainersInChild) {
    TempBundleDir const dir("multi");

    auto bundle_path = dir.path().string();

    int const code = runNested([&bundle_path]() -> int {
        coffin::container::ContainerManager mgr;

        // Create multiple containers.
        mgr.create("child-a", bundle_path);
        mgr.create("child-b", bundle_path);

        auto ids = mgr.list();
        if (ids.size() != 2) {
            return 1;
        }

        // Run (create + start) a third container.
        mgr.run("child-c", bundle_path);
        if (mgr.state("child-c") != "running") {
            return 2;
        }

        // Force-delete a running container.
        mgr.remove("child-c", true);

        ids = mgr.list();
        if (ids.size() != 2) {
            return 3;
        }

        // Clean up.
        mgr.remove("child-a", false);
        mgr.remove("child-b", false);

        if (!mgr.list().empty()) {
            return 4;
        }

        return 0;
    });

    EXPECT_EQ(code, 0) << "Multiple nested containers failed with code " << code;
}

/**
 * @name integration_NestedContainers_ErrorHandlingInChild
 * @brief Verify that error conditions are properly raised inside a child process.
 */
TEST(NestedContainersTest, integration_NestedContainers_ErrorHandlingInChild) {
    TempBundleDir const dir("errors");

    auto bundle_path = dir.path().string();

    int const code = runNested([&bundle_path]() -> int {
        coffin::container::ContainerManager mgr;

        // Creating a container with the same ID should throw.
        mgr.create("dup", bundle_path);
        if (!throws([&] { mgr.create("dup", bundle_path); })) {
            return 1;
        }

        // Deleting a non-existent container should throw.
        if (!throws([&] { mgr.remove("nonexistent", false); })) {
            return 2;
        }

        // Deleting a running container without force should throw.
        mgr.start("dup");
        if (!throws([&] { mgr.remove("dup", false); })) {
            return 3;
        }

        mgr.remove("dup", true);
        return 0;
    });

    EXPECT_EQ(code, 0) << "Error handling in nested context failed with code " << code;
}

#endif  // __linux__
