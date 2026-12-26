/**
 * @file unit_CgroupManager.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include <utility>
#ifdef __linux__

#include "coffin/cgroup/CgroupManager.h"

#include <filesystem>
#include <gtest/gtest.h>

/**
 * @name unit_CgroupManager_Construction
 * @brief Verify that CgroupManager constructs with a container ID.
 */
TEST(CgroupManagerTest, unit_CgroupManager_Construction) {
    coffin::cgroup::CgroupManager const mgr("test-cgroup-1");

    EXPECT_FALSE(mgr.isAvailable());
    EXPECT_EQ(mgr.cgroupPath(), std::filesystem::path("/sys/fs/cgroup/coffin/test-cgroup-1"));
}

/**
 * @name unit_CgroupManager_CgroupV2Check
 * @brief Verify the static cgroup v2 availability check.
 */
TEST(CgroupManagerTest, unit_CgroupManager_CgroupV2Check) {
    // This test simply verifies the check runs without crashing.
    // The result depends on the host environment.
    bool const available = coffin::cgroup::CgroupManager::isCgroupV2Available();
    // No assertion on the value; just verify it does not throw.
    (void)available;
}

/**
 * @name unit_CgroupManager_SetupGraceful
 * @brief Verify that setup() handles unavailable cgroup v2 gracefully.
 */
TEST(CgroupManagerTest, unit_CgroupManager_SetupGraceful) {
    coffin::cgroup::CgroupManager mgr("test-cgroup-setup");

    // Setup may succeed or fail depending on the environment.
    // It should not throw.
    bool const result = mgr.setup();

    if (result) {
        EXPECT_TRUE(mgr.isAvailable());
    } else {
        EXPECT_FALSE(mgr.isAvailable());
    }
}

/**
 * @name unit_CgroupManager_MemoryLimitUnavailable
 * @brief Verify that setMemoryLimit returns false when cgroup is not available.
 */
TEST(CgroupManagerTest, unit_CgroupManager_MemoryLimitUnavailable) {
    coffin::cgroup::CgroupManager mgr("test-cgroup-memlimit");

    // Without setup(), cgroup is not available.
    EXPECT_FALSE(mgr.setMemoryLimit(1024 * 1024));
}

/**
 * @name unit_CgroupManager_CpuLimitUnavailable
 * @brief Verify that setCpuLimit returns false when cgroup is not available.
 */
TEST(CgroupManagerTest, unit_CgroupManager_CpuLimitUnavailable) {
    coffin::cgroup::CgroupManager mgr("test-cgroup-cpulimit");

    // Without setup(), cgroup is not available.
    EXPECT_FALSE(mgr.setCpuLimit({.quota_usec = 50000}));
}

/**
 * @name unit_CgroupManager_MemoryUsageUnavailable
 * @brief Verify that memoryUsage returns 0 when cgroup is not available.
 */
TEST(CgroupManagerTest, unit_CgroupManager_MemoryUsageUnavailable) {
    coffin::cgroup::CgroupManager const mgr("test-cgroup-memusage");

    EXPECT_EQ(mgr.memoryUsage(), 0U);
}

/**
 * @name unit_CgroupManager_CpuStatsUnavailable
 * @brief Verify that cpuStats returns zeroed stats when cgroup is not available.
 */
TEST(CgroupManagerTest, unit_CgroupManager_CpuStatsUnavailable) {
    coffin::cgroup::CgroupManager const mgr("test-cgroup-cpustats");

    auto stats = mgr.cpuStats();
    EXPECT_EQ(stats.usage_usec, 0U);
    EXPECT_EQ(stats.user_usec, 0U);
    EXPECT_EQ(stats.system_usec, 0U);
}

/**
 * @name unit_CgroupManager_MoveConstruction
 * @brief Verify that CgroupManager can be move-constructed.
 */
TEST(CgroupManagerTest, unit_CgroupManager_MoveConstruction) {
    coffin::cgroup::CgroupManager mgr1("test-cgroup-move");
    coffin::cgroup::CgroupManager const mgr2(std::move(mgr1));

    EXPECT_EQ(mgr2.cgroupPath(), std::filesystem::path("/sys/fs/cgroup/coffin/test-cgroup-move"));
}

/**
 * @name unit_CgroupManager_SetupAndLimits
 * @brief If cgroup v2 is available, test setting limits and reading usage.
 */
TEST(CgroupManagerTest, unit_CgroupManager_SetupAndLimits) {
    if (!coffin::cgroup::CgroupManager::isCgroupV2Available()) {
        GTEST_SKIP() << "cgroup v2 not available";
    }

    coffin::cgroup::CgroupManager mgr("test-cgroup-limits");

    if (!mgr.setup()) {
        GTEST_SKIP() << "cgroup setup failed (permissions)";
    }

    // Try setting memory limit.
    bool const mem_result = mgr.setMemoryLimit(256 * 1024 * 1024);
    // May fail due to permissions; just verify no crash.
    (void)mem_result;

    // Try setting CPU limit.
    bool const cpu_result = mgr.setCpuLimit({.quota_usec = 50000, .period_usec = 100000});
    (void)cpu_result;

    // Read usage (may be 0 or actual value).
    auto mem_usage = mgr.memoryUsage();
    (void)mem_usage;

    auto cpu_stats = mgr.cpuStats();
    (void)cpu_stats;
}

#endif  // __linux__
