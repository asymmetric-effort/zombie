/**
 * @file unit_CgroupManager.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include <utility>
#ifdef __linux__

#include "coffin/cgroup/CgroupManager.h"
#include "coffin/test/CgroupLimit.h"

#include <gtest/gtest.h>

#include <cstdint>
#include <filesystem>
#include <string>

namespace {

/// @brief Memory limit for the tests, 256 MiB in bytes.
constexpr std::uint64_t kMemoryLimit = 268435456;

}  // namespace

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
    coffin::cgroup::CgroupManager const mgr("test-cgroup-memlimit");

    // Without setup(), cgroup is not available.
    EXPECT_FALSE(mgr.setMemoryLimit(kMemoryLimit));
}

/**
 * @name unit_CgroupManager_CpuLimitUnavailable
 * @brief Verify that setCpuLimit returns false when cgroup is not available.
 */
TEST(CgroupManagerTest, unit_CgroupManager_CpuLimitUnavailable) {
    coffin::cgroup::CgroupManager const mgr("test-cgroup-cpulimit");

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

    // The kernel must have each limit that the manager reports as set. Without
    // the controllers, the files do not exist and the manager reports a failure.
    EXPECT_EQ(mgr.setMemoryLimit(kMemoryLimit),
              coffin::test::readLimit(mgr.cgroupPath() / "memory.max") == std::to_string(kMemoryLimit));
    EXPECT_EQ(mgr.setCpuLimit({.quota_usec = 50000, .period_usec = 100000}),
              coffin::test::readLimit(mgr.cgroupPath() / "cpu.max") == "50000 100000");

    // No process is in the group, so it used no CPU time.
    EXPECT_EQ(mgr.cpuStats().usage_usec, 0U);
}

#endif  // __linux__
