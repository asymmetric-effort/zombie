/**
 * @file TempDirectory.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifndef COFFIN_TEST_TEMPDIRECTORY_H
#define COFFIN_TEST_TEMPDIRECTORY_H

#include <filesystem>

namespace coffin::test {

/**
 * @name TempDirectory
 * @brief A new, empty directory that exists as long as the object.
 */
class TempDirectory {
public:
    /**
     * @name TempDirectory
     * @brief Create a directory with a name that no other test has.
     * @throws coffin::SystemException if the directory cannot be created.
     */
    TempDirectory();

    /**
     * @name ~TempDirectory
     * @brief Remove the directory and its content.
     */
    ~TempDirectory();

    /// @name TempDirectory
    /// @brief Not copyable, because it removes its directory at the end.
    TempDirectory(const TempDirectory&) = delete;

    /// @name operator=
    /// @brief Not copyable, because it removes its directory at the end.
    TempDirectory& operator=(const TempDirectory&) = delete;

    /// @name TempDirectory
    /// @brief Not movable, because nothing needs to move it.
    TempDirectory(TempDirectory&&) = delete;

    /// @name operator=
    /// @brief Not movable, because nothing needs to move it.
    TempDirectory& operator=(TempDirectory&&) = delete;

    /**
     * @name path
     * @brief Return the path of the directory.
     * @return The absolute path.
     */
    [[nodiscard]] const std::filesystem::path& path() const noexcept;

private:
    /// @name path_
    /// @brief The absolute path of the directory.
    std::filesystem::path path_;
};

}  // namespace coffin::test

#endif  // COFFIN_TEST_TEMPDIRECTORY_H
