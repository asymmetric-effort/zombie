/**
 * @file e2e_CInterface.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief End-to-end tests for the libcoffin C interface boundary.
 *
 * Tests all C interface functions with valid inputs, NULL inputs,
 * nonexistent IDs, duplicate creates, and verifies that no C++
 * exceptions leak through the C boundary.
 */

#include "coffin/coffin.h"

#include <cstring>
#include <filesystem>
#include <fstream>
#include <gtest/gtest.h>
#include <string>
#include <vector>

namespace {

/**
 * @name TempBundleDir
 * @brief RAII helper that creates and cleans up a temporary OCI bundle directory.
 */
class TempBundleDir {
public:
    explicit TempBundleDir(const std::string& suffix)
        : path_(std::filesystem::temp_directory_path() / ("coffin_e2e_cif_" + suffix)) {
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
 * @name E2eCInterfaceTest
 * @brief Test fixture for C interface end-to-end tests.
 */
class E2eCInterfaceTest : public ::testing::Test {
protected:
    /**
     * @name TearDown
     * @brief Clean up any containers created during the test.
     */
    void TearDown() override {
        for (const auto& id : created_ids_) {
            coffin_delete(id.c_str(), 1);
        }
    }

    /**
     * @name trackContainer
     * @brief Track a container ID for cleanup in TearDown.
     * @param id Container ID to track.
     */
    void trackContainer(const std::string& id) { created_ids_.push_back(id); }

private:
    std::vector<std::string> created_ids_;
};

/**
 * @name e2e_CInterface_CreateWithValidInputs
 * @brief Verify coffin_create succeeds with valid ID and bundle path.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_CreateWithValidInputs) {
    TempBundleDir const dir("create_valid");
    trackContainer("cif-create-1");

    int const rc = coffin_create("cif-create-1", dir.path().c_str());
    EXPECT_EQ(rc, COFFIN_OK);
}

/**
 * @name e2e_CInterface_StateWithValidInputs
 * @brief Verify coffin_state returns "created" for a newly created container.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_StateWithValidInputs) {
    TempBundleDir const dir("state_valid");
    trackContainer("cif-state-1");

    ASSERT_EQ(coffin_create("cif-state-1", dir.path().c_str()), COFFIN_OK);

    char buf[256] = {};
    int const rc = coffin_state("cif-state-1", buf, sizeof(buf));
    EXPECT_EQ(rc, COFFIN_OK);
    EXPECT_STREQ(buf, "created");
}

/**
 * @name e2e_CInterface_StartWithValidInputs
 * @brief Verify coffin_start succeeds for a created container.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_StartWithValidInputs) {
    TempBundleDir const dir("start_valid");
    trackContainer("cif-start-1");

    ASSERT_EQ(coffin_create("cif-start-1", dir.path().c_str()), COFFIN_OK);

    int const rc = coffin_start("cif-start-1");
    EXPECT_EQ(rc, COFFIN_OK);
}

/**
 * @name e2e_CInterface_RunWithValidInputs
 * @brief Verify coffin_run creates and starts a container in one step.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_RunWithValidInputs) {
    TempBundleDir const dir("run_valid");
    trackContainer("cif-run-1");

    int const rc = coffin_run("cif-run-1", dir.path().c_str());
    EXPECT_EQ(rc, COFFIN_OK);

    char buf[256] = {};
    ASSERT_EQ(coffin_state("cif-run-1", buf, sizeof(buf)), COFFIN_OK);
    EXPECT_STREQ(buf, "running");
}

/**
 * @name e2e_CInterface_ListWithValidInputs
 * @brief Verify coffin_list returns container IDs.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_ListWithValidInputs) {
    TempBundleDir const dir("list_valid");
    trackContainer("cif-list-1");

    ASSERT_EQ(coffin_create("cif-list-1", dir.path().c_str()), COFFIN_OK);

    char buf[1024] = {};
    int const rc = coffin_list(buf, sizeof(buf));
    EXPECT_EQ(rc, COFFIN_OK);

    std::string const list_str(buf);
    EXPECT_NE(list_str.find("cif-list-1"), std::string::npos);
}

/**
 * @name e2e_CInterface_KillWithValidInputs
 * @brief Verify coffin_kill succeeds on a running container.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_KillWithValidInputs) {
    TempBundleDir const dir("kill_valid");
    trackContainer("cif-kill-1");

    ASSERT_EQ(coffin_create("cif-kill-1", dir.path().c_str()), COFFIN_OK);
    ASSERT_EQ(coffin_start("cif-kill-1"), COFFIN_OK);

    int const rc = coffin_kill("cif-kill-1", 15);  // SIGTERM
    EXPECT_EQ(rc, COFFIN_OK);
}

/**
 * @name e2e_CInterface_DeleteWithValidInputs
 * @brief Verify coffin_delete removes a stopped container.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_DeleteWithValidInputs) {
    TempBundleDir const dir("delete_valid");

    ASSERT_EQ(coffin_create("cif-delete-1", dir.path().c_str()), COFFIN_OK);

    int const rc = coffin_delete("cif-delete-1", 0);
    EXPECT_EQ(rc, COFFIN_OK);

    char buf[256] = {};
    int const state_rc = coffin_state("cif-delete-1", buf, sizeof(buf));
    EXPECT_NE(state_rc, COFFIN_OK);
}

/**
 * @name e2e_CInterface_CreateNullId
 * @brief Verify coffin_create returns INVALID_ARGUMENT for NULL id.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_CreateNullId) {
    TempBundleDir const dir("null_id");
    int const rc = coffin_create(nullptr, dir.path().c_str());
    EXPECT_EQ(rc, COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_CreateNullBundlePath
 * @brief Verify coffin_create returns INVALID_ARGUMENT for NULL bundle path.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_CreateNullBundlePath) {
    int const rc = coffin_create("null-bundle", nullptr);
    EXPECT_EQ(rc, COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_StartNullId
 * @brief Verify coffin_start returns INVALID_ARGUMENT for NULL id.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_StartNullId) {
    int const rc = coffin_start(nullptr);
    EXPECT_EQ(rc, COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_RunNullInputs
 * @brief Verify coffin_run returns INVALID_ARGUMENT for NULL inputs.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_RunNullInputs) {
    TempBundleDir const dir("run_null");
    EXPECT_EQ(coffin_run(nullptr, dir.path().c_str()), COFFIN_ERR_INVALID_ARGUMENT);
    EXPECT_EQ(coffin_run("some-id", nullptr), COFFIN_ERR_INVALID_ARGUMENT);
    EXPECT_EQ(coffin_run(nullptr, nullptr), COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_StateNullInputs
 * @brief Verify coffin_state returns INVALID_ARGUMENT for NULL inputs.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_StateNullInputs) {
    char buf[256] = {};
    EXPECT_EQ(coffin_state(nullptr, buf, sizeof(buf)), COFFIN_ERR_INVALID_ARGUMENT);
    EXPECT_EQ(coffin_state("some-id", nullptr, 256), COFFIN_ERR_INVALID_ARGUMENT);
    EXPECT_EQ(coffin_state("some-id", buf, 0), COFFIN_ERR_INVALID_ARGUMENT);
    EXPECT_EQ(coffin_state("some-id", buf, -1), COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_ListNullInputs
 * @brief Verify coffin_list returns INVALID_ARGUMENT for NULL buffer.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_ListNullInputs) {
    EXPECT_EQ(coffin_list(nullptr, 256), COFFIN_ERR_INVALID_ARGUMENT);
    char buf[256] = {};
    EXPECT_EQ(coffin_list(buf, 0), COFFIN_ERR_INVALID_ARGUMENT);
    EXPECT_EQ(coffin_list(buf, -1), COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_KillNullId
 * @brief Verify coffin_kill returns INVALID_ARGUMENT for NULL id.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_KillNullId) {
    EXPECT_EQ(coffin_kill(nullptr, 9), COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_DeleteNullId
 * @brief Verify coffin_delete returns INVALID_ARGUMENT for NULL id.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_DeleteNullId) {
    EXPECT_EQ(coffin_delete(nullptr, 0), COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_StateNonexistentId
 * @brief Verify coffin_state returns error for nonexistent container.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_StateNonexistentId) {
    char buf[256] = {};
    int const rc = coffin_state("nonexistent-cif-xyz", buf, sizeof(buf));
    EXPECT_NE(rc, COFFIN_OK);
}

/**
 * @name e2e_CInterface_StartNonexistentId
 * @brief Verify coffin_start returns error for nonexistent container.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_StartNonexistentId) {
    int const rc = coffin_start("nonexistent-cif-start");
    EXPECT_NE(rc, COFFIN_OK);
}

/**
 * @name e2e_CInterface_KillNonexistentId
 * @brief Verify coffin_kill returns error for nonexistent container.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_KillNonexistentId) {
    int const rc = coffin_kill("nonexistent-cif-kill", 9);
    EXPECT_NE(rc, COFFIN_OK);
}

/**
 * @name e2e_CInterface_DeleteNonexistentId
 * @brief Verify coffin_delete returns error for nonexistent container.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_DeleteNonexistentId) {
    int const rc = coffin_delete("nonexistent-cif-del", 0);
    EXPECT_NE(rc, COFFIN_OK);
}

/**
 * @name e2e_CInterface_DuplicateCreate
 * @brief Verify that creating a container with an already existing ID returns error.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_DuplicateCreate) {
    TempBundleDir const dir("dup_create");
    trackContainer("cif-dup-1");

    ASSERT_EQ(coffin_create("cif-dup-1", dir.path().c_str()), COFFIN_OK);

    int const rc = coffin_create("cif-dup-1", dir.path().c_str());
    EXPECT_NE(rc, COFFIN_OK);
}

/**
 * @name e2e_CInterface_StartWithoutCreate
 * @brief Verify that starting a nonexistent container returns error.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_StartWithoutCreate) {
    int const rc = coffin_start("cif-never-created");
    EXPECT_NE(rc, COFFIN_OK);
}

/**
 * @name e2e_CInterface_DeleteRunningWithoutForce
 * @brief Verify that deleting a running container without force returns error.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_DeleteRunningWithoutForce) {
    TempBundleDir const dir("del_running");
    trackContainer("cif-del-running-1");

    ASSERT_EQ(coffin_create("cif-del-running-1", dir.path().c_str()), COFFIN_OK);
    ASSERT_EQ(coffin_start("cif-del-running-1"), COFFIN_OK);

    int const rc = coffin_delete("cif-del-running-1", 0);
    EXPECT_NE(rc, COFFIN_OK);
}

/**
 * @name e2e_CInterface_NoExceptionsLeak
 * @brief Verify that all C interface functions return error codes and never throw.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_NoExceptionsLeak) {
    // All of these should return error codes without throwing.
    char buf[256] = {};

    EXPECT_NO_THROW({
        coffin_create(nullptr, nullptr);
        coffin_start(nullptr);
        coffin_run(nullptr, nullptr);
        coffin_state(nullptr, nullptr, 0);
        coffin_list(nullptr, 0);
        coffin_kill(nullptr, 0);
        coffin_delete(nullptr, 0);
    });

    EXPECT_NO_THROW({
        coffin_start("no-such-container-xyz");
        coffin_state("no-such-container-xyz", buf, sizeof(buf));
        coffin_kill("no-such-container-xyz", 9);
        coffin_delete("no-such-container-xyz", 1);
    });
}

/**
 * @name e2e_CInterface_SendFdNullInputs
 * @brief Verify coffin_send_fd returns INVALID_ARGUMENT for NULL fds.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_SendFdNullInputs) {
    EXPECT_EQ(coffin_send_fd(0, nullptr, 1), COFFIN_ERR_INVALID_ARGUMENT);
    int const fd = 0;
    EXPECT_EQ(coffin_send_fd(0, &fd, 0), COFFIN_ERR_INVALID_ARGUMENT);
    EXPECT_EQ(coffin_send_fd(0, &fd, -1), COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_RecvFdNullInputs
 * @brief Verify coffin_recv_fd returns INVALID_ARGUMENT for NULL buffer.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_RecvFdNullInputs) {
    EXPECT_EQ(coffin_recv_fd(0, nullptr, 1), COFFIN_ERR_INVALID_ARGUMENT);
    int fd = 0;
    EXPECT_EQ(coffin_recv_fd(0, &fd, 0), COFFIN_ERR_INVALID_ARGUMENT);
    EXPECT_EQ(coffin_recv_fd(0, &fd, -1), COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_SetLogSocketNullPath
 * @brief Verify coffin_set_log_socket returns INVALID_ARGUMENT for NULL path.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_SetLogSocketNullPath) {
    EXPECT_EQ(coffin_set_log_socket(nullptr), COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_SetStatsSocketNullPath
 * @brief Verify coffin_set_stats_socket returns INVALID_ARGUMENT for NULL path.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_SetStatsSocketNullPath) {
    EXPECT_EQ(coffin_set_stats_socket(nullptr), COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_SetMemoryLimitNullId
 * @brief Verify coffin_set_memory_limit returns INVALID_ARGUMENT for NULL id.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_SetMemoryLimitNullId) {
    EXPECT_EQ(coffin_set_memory_limit(nullptr, 1024), COFFIN_ERR_INVALID_ARGUMENT);
}

/**
 * @name e2e_CInterface_SetCpuLimitNullId
 * @brief Verify coffin_set_cpu_limit returns INVALID_ARGUMENT for NULL id.
 */
TEST_F(E2eCInterfaceTest, e2e_CInterface_SetCpuLimitNullId) {
    const coffin_cpu_limit limit{.quota_usec = 50000, .period_usec = 100000};
    EXPECT_EQ(coffin_set_cpu_limit(nullptr, &limit), COFFIN_ERR_INVALID_ARGUMENT);
    EXPECT_EQ(coffin_set_cpu_limit("container", nullptr), COFFIN_ERR_INVALID_ARGUMENT);
}
