/**
 * @file unit_ContainerManager.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/container/ContainerManager.h"
#include "coffin/test/TempBundle.h"

#include <gtest/gtest.h>

#include <algorithm>
#include <csignal>
#include <filesystem>
#include <string>

/**
 * @name unit_ContainerManager_CreateAndState
 * @brief Verify that creating a container puts it in created state.
 */
TEST(ContainerManagerTest, unit_ContainerManager_CreateAndState) {
    coffin::test::TempBundle const dir;
    coffin::container::ContainerManager mgr;

    mgr.create("c1", dir.path().string());
    EXPECT_EQ(mgr.state("c1"), "created");
}

/**
 * @name unit_ContainerManager_StartAfterCreate
 * @brief Verify that starting a created container transitions to running state.
 */
TEST(ContainerManagerTest, unit_ContainerManager_StartAfterCreate) {
    coffin::test::TempBundle const dir;
    coffin::container::ContainerManager mgr;

    mgr.create("c2", dir.path().string());
    mgr.start("c2");
    EXPECT_EQ(mgr.state("c2"), "running");
}

/**
 * @name unit_ContainerManager_Run
 * @brief Verify that run creates and starts a container in one step.
 */
TEST(ContainerManagerTest, unit_ContainerManager_Run) {
    coffin::test::TempBundle const dir;
    coffin::container::ContainerManager mgr;

    mgr.run("c3", dir.path().string());
    EXPECT_EQ(mgr.state("c3"), "running");
}

/**
 * @name unit_ContainerManager_List
 * @brief Verify that list returns all container IDs.
 */
TEST(ContainerManagerTest, unit_ContainerManager_List) {
    coffin::test::TempBundle const dir1;
    coffin::test::TempBundle const dir2;
    coffin::container::ContainerManager mgr;

    mgr.create("c4", dir1.path().string());
    mgr.create("c5", dir2.path().string());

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
    coffin::test::TempBundle const dir;
    coffin::container::ContainerManager mgr;

    mgr.run("c6", dir.path().string());
    mgr.kill("c6", SIGKILL);
    mgr.remove("c6", false);

    EXPECT_TRUE(mgr.list().empty());
}

/**
 * @name unit_ContainerManager_DeleteRunningWithoutForce
 * @brief Verify that deleting a running container without force throws.
 */
TEST(ContainerManagerTest, unit_ContainerManager_DeleteRunningWithoutForce) {
    coffin::test::TempBundle const dir;
    coffin::container::ContainerManager mgr;

    mgr.run("c7", dir.path().string());
    EXPECT_THROW(mgr.remove("c7", false), coffin::CoffinException);
}

/**
 * @name unit_ContainerManager_DeleteRunningWithForce
 * @brief Verify that deleting a running container with force succeeds.
 */
TEST(ContainerManagerTest, unit_ContainerManager_DeleteRunningWithForce) {
    coffin::test::TempBundle const dir;
    coffin::container::ContainerManager mgr;

    mgr.run("c8", dir.path().string());
    mgr.remove("c8", true);
    EXPECT_TRUE(mgr.list().empty());
}

/**
 * @name unit_ContainerManager_DeleteCreated
 * @brief Verify that deleting a created (not started) container succeeds.
 */
TEST(ContainerManagerTest, unit_ContainerManager_DeleteCreated) {
    coffin::test::TempBundle const dir;
    coffin::container::ContainerManager mgr;

    mgr.create("c9", dir.path().string());
    mgr.remove("c9", false);
    EXPECT_TRUE(mgr.list().empty());
}

/**
 * @name unit_ContainerManager_DuplicateCreate
 * @brief Verify that creating a container with an existing ID throws.
 */
TEST(ContainerManagerTest, unit_ContainerManager_DuplicateCreate) {
    coffin::test::TempBundle const dir;
    coffin::container::ContainerManager mgr;

    mgr.create("c10", dir.path().string());
    EXPECT_THROW(mgr.create("c10", dir.path().string()), coffin::CoffinException);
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
    coffin::test::TempBundle const dir;
    coffin::container::ContainerManager mgr;

    mgr.run("c11", dir.path().string());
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
