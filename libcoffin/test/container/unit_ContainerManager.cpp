/**
 * @file unit_ContainerManager.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/container/ContainerManager.h"

#include <gtest/gtest.h>

#include <algorithm>
#include <csignal>
#include <filesystem>
#include <fstream>
#include <string>

namespace {

/**
 * @name TempBundleDir
 * @brief RAII helper that creates and cleans up a temporary OCI bundle directory.
 */
class TempBundleDir {
public:
    explicit TempBundleDir()
        : path_(std::filesystem::temp_directory_path() / ("coffin_test_mgr_" + std::to_string(counter_++))) {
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
    [[nodiscard]] std::string pathString() const { return path_.string(); }

private:
    std::filesystem::path path_;
    static inline int counter_ = 0;
};

}  // anonymous namespace

/**
 * @name unit_ContainerManager_CreateAndState
 * @brief Verify that creating a container puts it in created state.
 */
TEST(ContainerManagerTest, unit_ContainerManager_CreateAndState) {
    TempBundleDir const dir;
    coffin::container::ContainerManager mgr;

    mgr.create("c1", dir.pathString());
    EXPECT_EQ(mgr.state("c1"), "created");
}

/**
 * @name unit_ContainerManager_StartAfterCreate
 * @brief Verify that starting a created container transitions to running state.
 */
TEST(ContainerManagerTest, unit_ContainerManager_StartAfterCreate) {
    TempBundleDir const dir;
    coffin::container::ContainerManager mgr;

    mgr.create("c2", dir.pathString());
    mgr.start("c2");
    EXPECT_EQ(mgr.state("c2"), "running");
}

/**
 * @name unit_ContainerManager_Run
 * @brief Verify that run creates and starts a container in one step.
 */
TEST(ContainerManagerTest, unit_ContainerManager_Run) {
    TempBundleDir const dir;
    coffin::container::ContainerManager mgr;

    mgr.run("c3", dir.pathString());
    EXPECT_EQ(mgr.state("c3"), "running");
}

/**
 * @name unit_ContainerManager_List
 * @brief Verify that list returns all container IDs.
 */
TEST(ContainerManagerTest, unit_ContainerManager_List) {
    TempBundleDir const dir1;
    TempBundleDir const dir2;
    coffin::container::ContainerManager mgr;

    mgr.create("c4", dir1.pathString());
    mgr.create("c5", dir2.pathString());

    auto ids = mgr.list();
    EXPECT_EQ(ids.size(), 2U);
    std::ranges::sort(ids);
    EXPECT_EQ(ids[0], "c4");
    EXPECT_EQ(ids[1], "c5");
}

/**
 * @name unit_ContainerManager_ListEmpty
 * @brief Verify that list returns an empty vector when no containers exist.
 */
TEST(ContainerManagerTest, unit_ContainerManager_ListEmpty) {
    coffin::container::ContainerManager mgr;
    auto ids = mgr.list();
    EXPECT_TRUE(ids.empty());
}

/**
 * @name unit_ContainerManager_DeleteStopped
 * @brief Verify that deleting a stopped container succeeds.
 */
TEST(ContainerManagerTest, unit_ContainerManager_DeleteStopped) {
    TempBundleDir const dir;
    coffin::container::ContainerManager mgr;

    mgr.run("c6", dir.pathString());
    mgr.kill("c6", SIGKILL);
    mgr.remove("c6", false);

    EXPECT_TRUE(mgr.list().empty());
}

/**
 * @name unit_ContainerManager_DeleteRunningWithoutForce
 * @brief Verify that deleting a running container without force throws.
 */
TEST(ContainerManagerTest, unit_ContainerManager_DeleteRunningWithoutForce) {
    TempBundleDir const dir;
    coffin::container::ContainerManager mgr;

    mgr.run("c7", dir.pathString());
    EXPECT_THROW(mgr.remove("c7", false), coffin::CoffinException);
}

/**
 * @name unit_ContainerManager_DeleteRunningWithForce
 * @brief Verify that deleting a running container with force succeeds.
 */
TEST(ContainerManagerTest, unit_ContainerManager_DeleteRunningWithForce) {
    TempBundleDir const dir;
    coffin::container::ContainerManager mgr;

    mgr.run("c8", dir.pathString());
    mgr.remove("c8", true);
    EXPECT_TRUE(mgr.list().empty());
}

/**
 * @name unit_ContainerManager_DeleteCreated
 * @brief Verify that deleting a created (not started) container succeeds.
 */
TEST(ContainerManagerTest, unit_ContainerManager_DeleteCreated) {
    TempBundleDir const dir;
    coffin::container::ContainerManager mgr;

    mgr.create("c9", dir.pathString());
    mgr.remove("c9", false);
    EXPECT_TRUE(mgr.list().empty());
}

/**
 * @name unit_ContainerManager_DuplicateCreate
 * @brief Verify that creating a container with an existing ID throws.
 */
TEST(ContainerManagerTest, unit_ContainerManager_DuplicateCreate) {
    TempBundleDir const dir;
    coffin::container::ContainerManager mgr;

    mgr.create("c10", dir.pathString());
    EXPECT_THROW(mgr.create("c10", dir.pathString()), coffin::CoffinException);
}

/**
 * @name unit_ContainerManager_StateNotFound
 * @brief Verify that querying state of a nonexistent container throws.
 */
TEST(ContainerManagerTest, unit_ContainerManager_StateNotFound) {
    coffin::container::ContainerManager mgr;
    EXPECT_THROW((void)mgr.state("nonexistent"), coffin::CoffinException);
}

/**
 * @name unit_ContainerManager_StartNotFound
 * @brief Verify that starting a nonexistent container throws.
 */
TEST(ContainerManagerTest, unit_ContainerManager_StartNotFound) {
    coffin::container::ContainerManager mgr;
    EXPECT_THROW(mgr.start("nonexistent"), coffin::CoffinException);
}

/**
 * @name unit_ContainerManager_KillPlaceholder
 * @brief Verify that kill transitions a running container to stopped.
 */
TEST(ContainerManagerTest, unit_ContainerManager_KillPlaceholder) {
    TempBundleDir const dir;
    coffin::container::ContainerManager mgr;

    mgr.run("c11", dir.pathString());
    mgr.kill("c11", SIGTERM);
    EXPECT_EQ(mgr.state("c11"), "stopped");
}

/**
 * @name unit_ContainerManager_InvalidBundle
 * @brief Verify that creating with an invalid bundle path throws.
 */
TEST(ContainerManagerTest, unit_ContainerManager_InvalidBundle) {
    coffin::container::ContainerManager mgr;
    EXPECT_THROW(mgr.create("c12", "/tmp/nonexistent_bundle_path"), coffin::CoffinException);
}
