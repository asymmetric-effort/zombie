/**
 * @file TempBundle.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/test/TempBundle.h"

#include <filesystem>
#include <fstream>

namespace coffin::test {

/**
 * @name TempBundle
 * @brief Create the bundle.
 */
TempBundle::TempBundle() {
    std::ofstream(path() / "config.json") << "{}";
    for (const auto* name : {"proc", "dev", "tmp", "mnt"}) {
        std::filesystem::create_directories(rootfs() / name);
    }
}

/**
 * @name path
 * @brief Return the path of the bundle.
 * @return The absolute path.
 */
const std::filesystem::path& TempBundle::path() const noexcept { return directory_.path(); }

/**
 * @name rootfs
 * @brief Return the path of the root filesystem.
 * @return The absolute path.
 */
std::filesystem::path TempBundle::rootfs() const { return path() / "rootfs"; }

}  // namespace coffin::test
