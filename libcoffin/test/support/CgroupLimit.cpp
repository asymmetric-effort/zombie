/**
 * @file CgroupLimit.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/test/CgroupLimit.h"

#include <filesystem>
#include <fstream>
#include <string>

namespace coffin::test {

/**
 * @name readLimit
 * @brief Read a limit of a cgroup from the kernel.
 * @param file The path of the file with the limit.
 * @return The first line of the file, or nothing if it does not exist.
 */
std::string readLimit(const std::filesystem::path& file) {
    std::ifstream stream(file);
    std::string line;
    std::getline(stream, line);
    return line;
}

}  // namespace coffin::test
