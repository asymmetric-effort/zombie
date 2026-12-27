/**
 * @file unit_SeccompFilter.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include <linux/bpf_common.h>
#ifdef __linux__

#include "coffin/security/SeccompFilter.h"

#include <gtest/gtest.h>

#include <algorithm>
#include <cstddef>
#include <linux/audit.h>
#include <linux/seccomp.h>
#include <memory>
#include <sys/syscall.h>

namespace {

/// @brief Instructions of a filter that do not depend on the number of calls.
constexpr std::size_t kFixedInstructions = 6;

}  // namespace

/**
 * @name unit_SeccompFilter_Construction
 * @brief Verify that SeccompFilter constructs with a default allowed syscall list.
 */
TEST(SeccompFilterTest, unit_SeccompFilter_Construction) {
    coffin::security::SeccompFilter const filter;

    EXPECT_FALSE(filter.allowedSyscalls().empty());
}

/**
 * @name unit_SeccompFilter_AllowedSyscallsSorted
 * @brief Verify that the allowed syscall list is sorted.
 */
TEST(SeccompFilterTest, unit_SeccompFilter_AllowedSyscallsSorted) {
    coffin::security::SeccompFilter const filter;
    const auto& syscalls = filter.allowedSyscalls();

    EXPECT_TRUE(std::ranges::is_sorted(syscalls));
}

/**
 * @name unit_SeccompFilter_AllowedSyscallsContainEssentials
 * @brief Verify that essential Go runtime syscalls are in the allowed list.
 */
TEST(SeccompFilterTest, unit_SeccompFilter_AllowedSyscallsContainEssentials) {
    coffin::security::SeccompFilter const filter;
    const auto& syscalls = filter.allowedSyscalls();

    // Check a few essential syscalls that Go needs.
    EXPECT_NE(std::ranges::find(syscalls, SYS_read), syscalls.end());
    EXPECT_NE(std::ranges::find(syscalls, SYS_write), syscalls.end());
    EXPECT_NE(std::ranges::find(syscalls, SYS_mmap), syscalls.end());
    EXPECT_NE(std::ranges::find(syscalls, SYS_clone), syscalls.end());
    EXPECT_NE(std::ranges::find(syscalls, SYS_execve), syscalls.end());
    EXPECT_NE(std::ranges::find(syscalls, SYS_exit_group), syscalls.end());
    EXPECT_NE(std::ranges::find(syscalls, SYS_futex), syscalls.end());
    EXPECT_NE(std::ranges::find(syscalls, SYS_openat), syscalls.end());
    EXPECT_NE(std::ranges::find(syscalls, SYS_getrandom), syscalls.end());
    EXPECT_NE(std::ranges::find(syscalls, SYS_epoll_pwait), syscalls.end());
#ifdef __x86_64__
    EXPECT_NE(std::find(syscalls.begin(), syscalls.end(), SYS_arch_prctl), syscalls.end());
#endif
}

/**
 * @name unit_SeccompFilter_AllowedSyscallsNoDuplicates
 * @brief Verify that the allowed syscall list has no duplicates.
 */
TEST(SeccompFilterTest, unit_SeccompFilter_AllowedSyscallsNoDuplicates) {
    coffin::security::SeccompFilter const filter;
    auto syscalls = filter.allowedSyscalls();

    const auto unique_end = std::ranges::unique(syscalls);
    EXPECT_TRUE(unique_end.empty());
}

/**
 * @name unit_SeccompFilter_BuildProgram
 * @brief Verify that buildProgram produces a valid BPF program.
 */
TEST(SeccompFilterTest, unit_SeccompFilter_BuildProgram) {
    coffin::security::SeccompFilter const filter;
    auto prog = filter.buildProgram();

    // Program should have:
    // 3 (arch check) + 1 (load syscall nr) + N (syscall checks) + 1 (kill) + 1 (allow)
    // = N + 6 instructions.
    auto expected = filter.allowedSyscalls().size() + kFixedInstructions;
    EXPECT_EQ(prog.size(), expected);
}

/**
 * @name unit_SeccompFilter_InstructionCount
 * @brief Verify that instructionCount matches buildProgram size.
 */
TEST(SeccompFilterTest, unit_SeccompFilter_InstructionCount) {
    coffin::security::SeccompFilter const filter;

    EXPECT_EQ(filter.instructionCount(), filter.buildProgram().size());
}

/**
 * @name unit_SeccompFilter_ProgramStructure
 * @brief Verify the structure of the generated BPF program.
 */
TEST(SeccompFilterTest, unit_SeccompFilter_ProgramStructure) {
    coffin::security::SeccompFilter const filter;
    auto prog = filter.buildProgram();

    ASSERT_GE(prog.size(), 6U);

    // First instruction: load architecture (BPF_LD | BPF_W | BPF_ABS, offset 4).
    EXPECT_EQ(prog[0].code, static_cast<unsigned short>(BPF_LD | BPF_W | BPF_ABS));
    EXPECT_EQ(prog[0].k, 4U);

    // Second instruction: check architecture (BPF_JMP | BPF_JEQ | BPF_K).
    EXPECT_EQ(prog[1].code, static_cast<unsigned short>(BPF_JMP | BPF_JEQ | BPF_K));
#ifdef __x86_64__
    EXPECT_EQ(prog[1].k, static_cast<unsigned int>(AUDIT_ARCH_X86_64));
#elifdef __aarch64__
    EXPECT_EQ(prog[1].k, static_cast<unsigned int>(AUDIT_ARCH_AARCH64));
#else
    FAIL() << "no expected audit architecture for this build";
#endif

    // Third instruction: kill for wrong architecture.
    EXPECT_EQ(prog[2].code, static_cast<unsigned short>(BPF_RET | BPF_K));
    EXPECT_EQ(prog[2].k, SECCOMP_RET_KILL_PROCESS);

    // Fourth instruction: load syscall number (offset 0).
    EXPECT_EQ(prog[3].code, static_cast<unsigned short>(BPF_LD | BPF_W | BPF_ABS));
    EXPECT_EQ(prog[3].k, 0U);

    // Last instruction: ALLOW.
    EXPECT_EQ(prog.back().code, static_cast<unsigned short>(BPF_RET | BPF_K));
    EXPECT_EQ(prog.back().k, SECCOMP_RET_ALLOW);

    // Second-to-last instruction: KILL (default).
    EXPECT_EQ(prog[prog.size() - 2].code, static_cast<unsigned short>(BPF_RET | BPF_K));
    EXPECT_EQ(prog[prog.size() - 2].k, SECCOMP_RET_KILL_PROCESS);
}

/**
 * @name unit_SeccompFilter_CopyConstructor
 * @brief Verify that SeccompFilter can be copy-constructed.
 */
TEST(SeccompFilterTest, unit_SeccompFilter_CopyConstructor) {
    auto original = std::make_unique<coffin::security::SeccompFilter>();
    const auto expected = original->allowedSyscalls();
    coffin::security::SeccompFilter const copy(*original);

    // The copy must keep its own list of calls.
    original.reset();
    EXPECT_EQ(copy.allowedSyscalls(), expected);
}

/**
 * @name unit_SeccompFilter_ProgramMaxJump
 * @brief Verify that BPF jump offsets do not exceed 255 (uint8_t max).
 *
 * The BPF jt/jf fields are 8-bit. If the syscall list exceeds 255 entries,
 * the program would be invalid. Verify this constraint.
 */
TEST(SeccompFilterTest, unit_SeccompFilter_ProgramMaxJump) {
    coffin::security::SeccompFilter const filter;

    // The maximum jump offset is the number of syscalls (for the first check).
    // This must fit in a uint8_t.
    EXPECT_LE(filter.allowedSyscalls().size(), 255U);
}

#endif  // __linux__
