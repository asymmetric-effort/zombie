/**
 * @file TempBundle.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifndef COFFIN_TEST_TEMPBUNDLE_H
#define COFFIN_TEST_TEMPBUNDLE_H

#include "coffin/test/TempDirectory.h"

#include <filesystem>

namespace coffin::test {

/**
 * @name TempBundle
 * @brief An OCI bundle in a temporary directory, with an empty configuration.
 */
class TempBundle {
public:
    /**
     * @name TempBundle
     * @brief Create the bundle.
     *
     * Its root filesystem has the directories proc, dev, tmp and mnt.
     */
    TempBundle();

    /**
     * @name path
     * @brief Return the path of the bundle.
     * @return The absolute path.
     */
    [[nodiscard]] const std::filesystem::path& path() const noexcept;

    /**
     * @name rootfs
     * @brief Return the path of the root filesystem.
     * @return The absolute path.
     */
    [[nodiscard]] std::filesystem::path rootfs() const;

private:
    /// @name directory_
    /// @brief The directory of the bundle.
    TempDirectory directory_;
};

}  // namespace coffin::test

#endif  // COFFIN_TEST_TEMPBUNDLE_H
