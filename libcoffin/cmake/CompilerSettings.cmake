## @file CompilerSettings.cmake
## @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.

## @name CompilerSettings
## @brief Configure C++23 standard, Clang compiler flags and strict warnings.

set(CMAKE_CXX_STANDARD 23)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

# Warnings for the code of this project. Targets.cmake applies them to its own
# targets only, because third-party code does not pass them on every compiler.
set(LIBCOFFIN_WARNINGS
    -Wall
    -Wextra
    -Werror
    -Wpedantic
)

add_compile_options(
    -stdlib=libc++
    # cgo refuses objects that have embedded linker options.
    -fno-autolink
)

add_link_options(
    -stdlib=libc++
    -lc++abi
)
