/**
 * @file e2e_ResourceLimits.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief End-to-end tests for cgroup v2 resource limits and security measures.
 *
 * Tests cgroup memory and CPU limits, seccomp BPF filter construction
 * and application, capability dropping, and no_new_privs. Operations
 * that require privileges blocked by Docker are skipped with GTEST_SKIP().
 */

#ifdef __linux__

#include "coffin/cgroup/CgroupManager.h"
#include "coffin/security/Capabilities.h"
#include "coffin/security/SeccompFilter.h"
#include "coffin/test/CgroupLimit.h"
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <algorithm>
#include <cerrno>
#include <cstddef>
#include <cstdint>
#include <filesystem>
#include <linux/bpf_common.h>
#include <linux/filter.h>
#include <string>

namespace {

/// @brief Memory limit for the tests, 64 MiB in bytes.
constexpr std::uint64_t kMemoryLimit = 67108864;

/**
 * @name farthestJump
 * @brief Return how far an instruction can move the program forward.
 *
 * The offset of a jump starts at the instruction after it.
 *
 * @param instruction The instruction.
 * @return The number of instructions, or 0 for a return from the program.
 */
std::size_t farthestJump(const sock_filter& instruction) {
    if (BPF_CLASS(instruction.code) == BPF_RET) {
        return 0;
    }
    if (BPF_CLASS(instruction.code) != BPF_JMP) {
        return 1;
    }
    if (BPF_OP(instruction.code) == BPF_JA) {
        return std::size_t{1} + instruction.k;
    }
    return std::size_t{1} + std::max(instruction.jt, instruction.jf);
}

}  // namespace

/**
 * @name E2eResourceLimitsTest
 * @brief Test fixture for resource limits and security end-to-end tests.
 */
class E2eResourceLimitsTest : public ::testing::Test {};

/**
 * @name e2e_ResourceLimits_CgroupMemoryLimit
 * @brief Test setting cgroup v2 memory limit.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_CgroupMemoryLimit) {
    coffin::cgroup::CgroupManager mgr("e2e-mem-limit");
    bool const available = mgr.setup();

    if (!available) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (cgroup v2 not writable)";
    }

    bool const set = mgr.setMemoryLimit(kMemoryLimit);
    if (!set) {
        GTEST_SKIP() << "SKIPPED: cgroup directory not writable (requires delegated cgroup subtree)";
    }

    EXPECT_EQ(coffin::test::readLimit(mgr.cgroupPath() / "memory.max"), std::to_string(kMemoryLimit));
    EXPECT_EQ(mgr.memoryUsage(), 0U) << "no process is in the group";
}

/**
 * @name e2e_ResourceLimits_CgroupCpuLimit
 * @brief Test setting cgroup v2 CPU limit.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_CgroupCpuLimit) {
    coffin::cgroup::CgroupManager mgr("e2e-cpu-limit");
    bool const available = mgr.setup();

    if (!available) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (cgroup v2 not writable)";
    }

    bool const set = mgr.setCpuLimit({.quota_usec = 50000, .period_usec = 100000});  // 50% CPU
    if (!set) {
        GTEST_SKIP() << "SKIPPED: cgroup directory not writable (requires delegated cgroup subtree)";
    }

    EXPECT_EQ(coffin::test::readLimit(mgr.cgroupPath() / "cpu.max"), "50000 100000");
    EXPECT_EQ(mgr.cpuStats().usage_usec, 0U) << "no process is in the group";
}

/**
 * @name e2e_ResourceLimits_CgroupV2Availability
 * @brief Test cgroup v2 availability detection.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_CgroupV2Availability) {
    // The kernel lists the controllers in this file only for cgroup v2.
    EXPECT_EQ(coffin::cgroup::CgroupManager::isCgroupV2Available(),
              std::filesystem::exists("/sys/fs/cgroup/cgroup.controllers"));
}

/**
 * @name e2e_ResourceLimits_CgroupManagerPathIsSet
 * @brief Verify that CgroupManager sets a cgroup path after construction.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_CgroupManagerPathIsSet) {
    coffin::cgroup::CgroupManager const mgr("e2e-path-test");
    const auto& path = mgr.cgroupPath();
    EXPECT_FALSE(path.empty());
}

/**
 * @name e2e_ResourceLimits_CgroupMemoryUnlimited
 * @brief Test setting memory limit to 0 (unlimited).
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_CgroupMemoryUnlimited) {
    coffin::cgroup::CgroupManager mgr("e2e-mem-unlim");
    bool const available = mgr.setup();

    if (!available) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (cgroup v2 not writable)";
    }

    bool const set = mgr.setMemoryLimit(0);  // Unlimited
    if (!set) {
        GTEST_SKIP() << "SKIPPED: cgroup directory not writable (requires delegated cgroup subtree)";
    }
    EXPECT_EQ(coffin::test::readLimit(mgr.cgroupPath() / "memory.max"), "max");
}

/**
 * @name e2e_ResourceLimits_SeccompBuildProgram
 * @brief Test building a seccomp BPF filter program from the Go syscall list.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_SeccompBuildProgram) {
    coffin::security::SeccompFilter const filter;

    auto program = filter.buildProgram();

    // A valid BPF program should have multiple instructions.
    EXPECT_GT(program.size(), 0U);

    // The first instruction should be a load of the arch field (BPF_LD | BPF_W | BPF_ABS).
    // This verifies the arch check is present.
    EXPECT_EQ(program[0].code, BPF_LD | BPF_W | BPF_ABS);
}

/**
 * @name e2e_ResourceLimits_SeccompFilterInstructionCount
 * @brief Verify the seccomp filter has a reasonable instruction count.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_SeccompFilterInstructionCount) {
    coffin::security::SeccompFilter const filter;

    auto count = filter.instructionCount();
    // Must have at least: arch load, arch check, syscall load, one syscall check, default action.
    EXPECT_GE(count, 5U);
    // Should not exceed BPF program limit (4096 instructions).
    EXPECT_LE(count, 4096U);
}

/**
 * @name e2e_ResourceLimits_SeccompFilterAllowedSyscalls
 * @brief Verify the allowed syscall list is populated and sorted.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_SeccompFilterAllowedSyscalls) {
    coffin::security::SeccompFilter const filter;

    const auto& syscalls = filter.allowedSyscalls();
    EXPECT_GT(syscalls.size(), 0U);

    // Verify sorted.
    for (std::size_t i = 1; i < syscalls.size(); ++i) {
        EXPECT_LT(syscalls[i - 1], syscalls[i]) << "Syscall list is not sorted at index " << i;
    }
}

/**
 * @name e2e_ResourceLimits_SeccompFilterJumpBounds
 * @brief Verify that BPF jump targets are within bounds.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_SeccompFilterJumpBounds) {
    coffin::security::SeccompFilter const filter;
    auto program = filter.buildProgram();
    auto prog_len = program.size();

    for (std::size_t i = 0; i < prog_len; ++i) {
        EXPECT_LT(i + farthestJump(program[i]), prog_len) << "Jump out of bounds at instruction " << i;
    }
}

/**
 * @name e2e_ResourceLimits_SeccompApplyInChild
 * @brief Test applying seccomp filter in a child process.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_SeccompApplyInChild) {
    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::security::SeccompFilter const filter;
        filter.apply();
        return 0;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (seccomp apply blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_ResourceLimits_CapabilitiesDropAll
 * @brief Test dropping all capabilities in a child process.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_CapabilitiesDropAll) {
    const int exit_code = coffin::test::runInChild([&]() -> int {
        bool const succeeded = coffin::security::Capabilities::dropAll();
        if (!succeeded && errno == EPERM) {
            return coffin::test::kNotPermitted;
        }
        return succeeded ? 0 : 1;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (capability drop blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_ResourceLimits_SetNoNewPrivs
 * @brief Test setting no_new_privs in a child process.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_SetNoNewPrivs) {
    const int exit_code = coffin::test::runInChild([&]() -> int {
        bool const succeeded = coffin::security::Capabilities::setNoNewPrivs();
        if (!succeeded && errno == EPERM) {
            return coffin::test::kNotPermitted;
        }
        return succeeded && coffin::security::Capabilities::isNoNewPrivsSet() ? 0 : 1;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (no_new_privs blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_ResourceLimits_CapabilitiesApplyFull
 * @brief Test the full Capabilities.apply() (dropAll + setNoNewPrivs) in a child.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_CapabilitiesApplyFull) {
    const int exit_code = coffin::test::runInChild([&]() -> int {
        coffin::security::Capabilities::apply();
        return 0;
    });
    if (exit_code == coffin::test::kNotPermitted) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (capabilities apply blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_ResourceLimits_LastCapability
 * @brief Verify that lastCapability returns a valid capability number.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_LastCapability) {
    int const last = coffin::security::Capabilities::lastCapability();
    // On modern kernels, the last capability should be at least CAP_NET_ADMIN (12).
    // -1 means unknown.
    if (last >= 0) {
        EXPECT_GE(last, 12);
        EXPECT_LE(last, 64);  // Reasonable upper bound.
    }
}

#endif  // __linux__
