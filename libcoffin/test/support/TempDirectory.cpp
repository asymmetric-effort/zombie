/**
 * @file TempDirectory.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/test/TempDirectory.h"

#include "coffin/common/exceptions/SystemException.h"

#include <cerrno>
#include <cstdlib>
#include <filesystem>
#include <string>
#include <system_error>

namespace coffin::test {

/**
 * @name TempDirectory
 * @brief Create a directory with a name that no other test has.
 * @throws coffin::SystemException if the directory cannot be created.
 */
TempDirectory::TempDirectory() {
    std::string name = (std::filesystem::temp_directory_path() / "coffin_test_XXXXXX").string();
    if (::mkdtemp(name.data()) == nullptr) {
        throw SystemException("cannot create " + name, errno);
    }
    path_ = name;
}

/**
 * @name ~TempDirectory
 * @brief Remove the directory and its content.
 */
TempDirectory::~TempDirectory() {
    std::error_code error;
    std::filesystem::remove_all(path_, error);
}

/**
 * @name path
 * @brief Return the path of the directory.
 * @return The absolute path.
 */
const std::filesystem::path& TempDirectory::path() const noexcept { return path_; }

}  // namespace coffin::test
