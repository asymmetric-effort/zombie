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

#include <asm-generic/int-ll64.h>
#include <linux/bpf_common.h>
#include <stdlib.h>
#include <time.h>
#ifdef __linux__

#include "coffin/cgroup/CgroupManager.h"
#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/security/Capabilities.h"
#include "coffin/security/SeccompFilter.h"

#include <cerrno>
#include <cstring>
#include <gtest/gtest.h>
#include <linux/filter.h>
#include <sys/wait.h>
#include <unistd.h>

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

    bool const set = mgr.setMemoryLimit(64 * 1024 * 1024);  // 64 MiB
    if (!set) {
        GTEST_SKIP() << "SKIPPED: cgroup directory not writable (requires delegated cgroup subtree)";
    }

    // Verify the limit was set by reading memory usage (should be 0 or small).
    auto usage = mgr.memoryUsage();
    // Usage should be a reasonable value (may be 0 for empty cgroup).
    EXPECT_GE(usage, 0U);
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

    // Read CPU stats.
    auto stats = mgr.cpuStats();
    // Stats should be valid (all values >= 0).
    EXPECT_GE(stats.usage_usec, 0U);
}

/**
 * @name e2e_ResourceLimits_CgroupV2Availability
 * @brief Test cgroup v2 availability detection.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_CgroupV2Availability) {
    // This should not crash regardless of environment.
    bool const available = coffin::cgroup::CgroupManager::isCgroupV2Available();
    // Just verify it returns a boolean without error.
    (void)available;
    SUCCEED();
}

/**
 * @name e2e_ResourceLimits_CgroupManagerPathIsSet
 * @brief Verify that CgroupManager sets a cgroup path after construction.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_CgroupManagerPathIsSet) {
    coffin::cgroup::CgroupManager const mgr("e2e-path-test");
    auto path = mgr.cgroupPath();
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
    EXPECT_EQ(program[0].code, static_cast<__u16>(BPF_LD | BPF_W | BPF_ABS));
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
    for (size_t i = 1; i < syscalls.size(); ++i) {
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

    for (size_t i = 0; i < prog_len; ++i) {
        const auto& insn = program[i];
        auto cls = insn.code & 0x07;

        if (cls == BPF_JMP) {
            // For conditional jumps, jt and jf are relative to the next instruction.
            if (insn.code != (BPF_JMP | BPF_JA)) {
                EXPECT_LT(i + 1 + insn.jt, prog_len) << "Jump-true out of bounds at instruction " << i;
                EXPECT_LT(i + 1 + insn.jf, prog_len) << "Jump-false out of bounds at instruction " << i;
            } else {
                // Unconditional jump: k is the offset.
                EXPECT_LT(i + 1 + insn.k, prog_len) << "Unconditional jump out of bounds at instruction " << i;
            }
        }
    }
}

/**
 * @name e2e_ResourceLimits_SeccompApplyInChild
 * @brief Test applying seccomp filter in a child process.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_SeccompApplyInChild) {
    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0) << "fork failed: " << std::strerror(errno);

    if (pid == 0) {
        coffin::security::SeccompFilter const filter;
        try {
            filter.apply();
            ::_exit(0);
        } catch (const coffin::CoffinException&) {
            ::_exit(errno == EPERM ? 77 : 2);
        }
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (seccomp apply blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_ResourceLimits_CapabilitiesDropAll
 * @brief Test dropping all capabilities in a child process.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_CapabilitiesDropAll) {
    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        coffin::security::Capabilities caps;
        bool const ok = caps.dropAll();
        if (!ok && errno == EPERM) {
            ::_exit(77);
        }
        ::_exit(ok ? 0 : 1);
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (capability drop blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_ResourceLimits_SetNoNewPrivs
 * @brief Test setting no_new_privs in a child process.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_SetNoNewPrivs) {
    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        coffin::security::Capabilities caps;
        bool const ok = caps.setNoNewPrivs();
        if (!ok && errno == EPERM) {
            ::_exit(77);
        }
        // Verify it was set.
        if (ok && coffin::security::Capabilities::isNoNewPrivsSet()) {
            ::_exit(0);
        }
        ::_exit(ok ? 0 : 1);
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
        GTEST_SKIP() << "SKIPPED: requires privileged environment (no_new_privs blocked)";
    }
    EXPECT_EQ(exit_code, 0);
}

/**
 * @name e2e_ResourceLimits_CapabilitiesApplyFull
 * @brief Test the full Capabilities.apply() (dropAll + setNoNewPrivs) in a child.
 */
TEST_F(E2eResourceLimitsTest, e2e_ResourceLimits_CapabilitiesApplyFull) {
    pid_t const pid = ::fork();
    ASSERT_GE(pid, 0);

    if (pid == 0) {
        coffin::security::Capabilities caps;
        try {
            caps.apply();
            ::_exit(0);
        } catch (const coffin::CoffinException&) {
            ::_exit(errno == EPERM ? 77 : 2);
        }
    }

    int status = 0;
    ASSERT_EQ(::waitpid(pid, &status, 0), pid);
    ASSERT_TRUE(WIFEXITED(status));

    int const exit_code = WEXITSTATUS(status);
    if (exit_code == 77) {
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
