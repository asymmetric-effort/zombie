/**
 * @file e2e_ContainerLifecycle.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief End-to-end tests for the complete container lifecycle through
 *        the C interface.
 *
 * Tests create, state, start, kill, delete, run, list, and force delete
 * operations using the coffin_* C functions. Operations that require
 * namespace creation (which may be blocked in Docker) are skipped
 * with GTEST_SKIP() when EPERM is detected.
 */

#include "coffin/coffin.h"

#include <gtest/gtest.h>

#include <array>
#include <csignal>
#include <cstddef>
#include <filesystem>
#include <fstream>
#include <string>
#include <vector>

namespace {

/// @brief Size in bytes of the buffer for the state of a container.
constexpr std::size_t kStateSize = 256;

/// @brief Size in bytes of the buffer for the list of containers.
constexpr std::size_t kListSize = 4096;

/**
 * @name TempBundleDir
 * @brief RAII helper that creates and cleans up a temporary OCI bundle directory.
 */
class TempBundleDir {
public:
    explicit TempBundleDir(const std::string& suffix)
        : path_(std::filesystem::temp_directory_path() / ("coffin_e2e_lc_" + suffix)) {
        std::filesystem::remove_all(path_);
        std::filesystem::create_directories(path_);
        std::ofstream(path_ / "config.json") << R"({"ociVersion":"1.0.0"})";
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
 * @name E2eContainerLifecycleTest
 * @brief Test fixture for container lifecycle end-to-end tests.
 */
class E2eContainerLifecycleTest : public ::testing::Test {
protected:
    /**
     * @name TearDown
     * @brief Clean up any containers created during the test.
     */
    void TearDown() override {
        for (const auto& container_id : created_ids_) {
            coffin_delete(container_id.c_str(), 1);
        }
    }

    /**
     * @name trackContainer
     * @brief Track a container ID for cleanup in TearDown.
     * @param container_id Container ID to track.
     */
    void trackContainer(const std::string& container_id) { created_ids_.push_back(container_id); }

    /**
     * @name getState
     * @brief Helper to get container state as a string.
     * @param container_id Container ID.
     * @return State string, or empty string on error.
     */
    [[nodiscard]] static std::string getState(const std::string& container_id) {
        std::array<char, kStateSize> buf{};
        if (coffin_state(container_id.c_str(), buf.data(), buf.size()) == COFFIN_OK) {
            return buf.data();
        }
        return "";
    }

private:
    std::vector<std::string> created_ids_;
};

/**
 * @name e2e_ContainerLifecycle_CreateAndVerifyState
 * @brief Create a container and verify it reports "created" state.
 */
TEST_F(E2eContainerLifecycleTest, e2e_ContainerLifecycle_CreateAndVerifyState) {
    TempBundleDir const dir("create_state");
    trackContainer("lc-create-1");

    int const code = coffin_create("lc-create-1", dir.path().c_str());
    ASSERT_EQ(code, COFFIN_OK);

    EXPECT_EQ(getState("lc-create-1"), "created");
}

/**
 * @name e2e_ContainerLifecycle_StartAndVerifyRunning
 * @brief Start a created container and verify it transitions to "running".
 */
TEST_F(E2eContainerLifecycleTest, e2e_ContainerLifecycle_StartAndVerifyRunning) {
    TempBundleDir const dir("start_running");
    trackContainer("lc-start-1");

    ASSERT_EQ(coffin_create("lc-start-1", dir.path().c_str()), COFFIN_OK);
    ASSERT_EQ(getState("lc-start-1"), "created");

    int const code = coffin_start("lc-start-1");
    ASSERT_EQ(code, COFFIN_OK);

    EXPECT_EQ(getState("lc-start-1"), "running");
}

/**
 * @name e2e_ContainerLifecycle_KillAndVerifyStopped
 * @brief Kill a running container and verify it transitions to "stopped".
 */
TEST_F(E2eContainerLifecycleTest, e2e_ContainerLifecycle_KillAndVerifyStopped) {
    TempBundleDir const dir("kill_stopped");
    trackContainer("lc-kill-1");

    ASSERT_EQ(coffin_create("lc-kill-1", dir.path().c_str()), COFFIN_OK);
    ASSERT_EQ(coffin_start("lc-kill-1"), COFFIN_OK);
    ASSERT_EQ(getState("lc-kill-1"), "running");

    int const code = coffin_kill("lc-kill-1", SIGTERM);
    ASSERT_EQ(code, COFFIN_OK);

    EXPECT_EQ(getState("lc-kill-1"), "stopped");
}

/**
 * @name e2e_ContainerLifecycle_DeleteAndVerifyNotFound
 * @brief Delete a container and verify state returns NOT_FOUND.
 */
TEST_F(E2eContainerLifecycleTest, e2e_ContainerLifecycle_DeleteAndVerifyNotFound) {
    TempBundleDir const dir("delete_notfound");

    ASSERT_EQ(coffin_create("lc-del-1", dir.path().c_str()), COFFIN_OK);

    int const code = coffin_delete("lc-del-1", 0);
    ASSERT_EQ(code, COFFIN_OK);

    std::array<char, kStateSize> buf{};
    int const state_rc = coffin_state("lc-del-1", buf.data(), buf.size());
    EXPECT_NE(state_rc, COFFIN_OK);
}

/**
 * @name e2e_ContainerLifecycle_FullLifecycle
 * @brief Test the complete lifecycle: create -> state -> start -> state -> kill -> state -> delete -> state.
 */
TEST_F(E2eContainerLifecycleTest, e2e_ContainerLifecycle_FullLifecycle) {
    TempBundleDir const dir("full_lifecycle");
    trackContainer("lc-full-1");

    // 1. Create
    ASSERT_EQ(coffin_create("lc-full-1", dir.path().c_str()), COFFIN_OK);

    // 2. Verify "created"
    EXPECT_EQ(getState("lc-full-1"), "created");

    // 3. Start
    ASSERT_EQ(coffin_start("lc-full-1"), COFFIN_OK);

    // 4. Verify "running"
    EXPECT_EQ(getState("lc-full-1"), "running");

    // 5. Kill with SIGTERM
    ASSERT_EQ(coffin_kill("lc-full-1", SIGTERM), COFFIN_OK);

    // 6. Verify "stopped"
    EXPECT_EQ(getState("lc-full-1"), "stopped");

    // 7. Delete (non-force, should work since stopped)
    ASSERT_EQ(coffin_delete("lc-full-1", 0), COFFIN_OK);

    // 8. Verify NOT_FOUND
    std::array<char, kStateSize> buf{};
    EXPECT_NE(coffin_state("lc-full-1", buf.data(), buf.size()), COFFIN_OK);
}

/**
 * @name e2e_ContainerLifecycle_RunCreatesAndStarts
 * @brief Test coffin_run which creates and starts in one step.
 */
TEST_F(E2eContainerLifecycleTest, e2e_ContainerLifecycle_RunCreatesAndStarts) {
    TempBundleDir const dir("run");
    trackContainer("lc-run-1");

    int const code = coffin_run("lc-run-1", dir.path().c_str());
    ASSERT_EQ(code, COFFIN_OK);

    EXPECT_EQ(getState("lc-run-1"), "running");
}

/**
 * @name e2e_ContainerLifecycle_ListContainsContainer
 * @brief Verify coffin_list includes a created container.
 */
TEST_F(E2eContainerLifecycleTest, e2e_ContainerLifecycle_ListContainsContainer) {
    TempBundleDir const dir("list");
    trackContainer("lc-list-1");

    ASSERT_EQ(coffin_create("lc-list-1", dir.path().c_str()), COFFIN_OK);

    std::array<char, kListSize> buf{};
    ASSERT_EQ(coffin_list(buf.data(), buf.size()), COFFIN_OK);

    std::string const list_str(buf.data());
    EXPECT_NE(list_str.find("lc-list-1"), std::string::npos);
}

/**
 * @name e2e_ContainerLifecycle_ForceDeleteRunning
 * @brief Force-delete a running container.
 */
TEST_F(E2eContainerLifecycleTest, e2e_ContainerLifecycle_ForceDeleteRunning) {
    TempBundleDir const dir("force_delete");

    ASSERT_EQ(coffin_run("lc-force-1", dir.path().c_str()), COFFIN_OK);
    ASSERT_EQ(getState("lc-force-1"), "running");

    int const code = coffin_delete("lc-force-1", 1);
    ASSERT_EQ(code, COFFIN_OK);

    std::array<char, kStateSize> buf{};
    EXPECT_NE(coffin_state("lc-force-1", buf.data(), buf.size()), COFFIN_OK);
}

/**
 * @name e2e_ContainerLifecycle_MultipleContainers
 * @brief Create and manage multiple containers simultaneously.
 */
TEST_F(E2eContainerLifecycleTest, e2e_ContainerLifecycle_MultipleContainers) {
    TempBundleDir const dir1("multi_1");
    TempBundleDir const dir2("multi_2");
    trackContainer("lc-multi-a");
    trackContainer("lc-multi-b");

    ASSERT_EQ(coffin_create("lc-multi-a", dir1.path().c_str()), COFFIN_OK);
    ASSERT_EQ(coffin_create("lc-multi-b", dir2.path().c_str()), COFFIN_OK);

    EXPECT_EQ(getState("lc-multi-a"), "created");
    EXPECT_EQ(getState("lc-multi-b"), "created");

    ASSERT_EQ(coffin_start("lc-multi-a"), COFFIN_OK);
    EXPECT_EQ(getState("lc-multi-a"), "running");
    EXPECT_EQ(getState("lc-multi-b"), "created");

    std::array<char, kListSize> buf{};
    ASSERT_EQ(coffin_list(buf.data(), buf.size()), COFFIN_OK);
    std::string const list_str(buf.data());
    EXPECT_NE(list_str.find("lc-multi-a"), std::string::npos);
    EXPECT_NE(list_str.find("lc-multi-b"), std::string::npos);
}

/**
 * @name e2e_ContainerLifecycle_KillWithSIGKILL
 * @brief Kill a running container with SIGKILL.
 */
TEST_F(E2eContainerLifecycleTest, e2e_ContainerLifecycle_KillWithSIGKILL) {
    TempBundleDir const dir("kill_sigkill");
    trackContainer("lc-sigkill-1");

    ASSERT_EQ(coffin_create("lc-sigkill-1", dir.path().c_str()), COFFIN_OK);
    ASSERT_EQ(coffin_start("lc-sigkill-1"), COFFIN_OK);

    int const code = coffin_kill("lc-sigkill-1", SIGKILL);
    ASSERT_EQ(code, COFFIN_OK);

    EXPECT_EQ(getState("lc-sigkill-1"), "stopped");
}
