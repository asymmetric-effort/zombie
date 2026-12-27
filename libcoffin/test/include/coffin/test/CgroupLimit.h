/**
 * @file CgroupLimit.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifndef COFFIN_TEST_CGROUPLIMIT_H
#define COFFIN_TEST_CGROUPLIMIT_H

#include <filesystem>
#include <string>

namespace coffin::test {

/**
 * @name readLimit
 * @brief Read a limit of a cgroup from the kernel.
 * @param file The path of the file with the limit.
 * @return The first line of the file, or nothing if it does not exist.
 */
std::string readLimit(const std::filesystem::path& file);

}  // namespace coffin::test

#endif  // COFFIN_TEST_CGROUPLIMIT_H
