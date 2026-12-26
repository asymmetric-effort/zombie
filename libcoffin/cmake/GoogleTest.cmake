## @file GoogleTest.cmake
## @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.

## @name GoogleTest
## @brief Fetch and configure GoogleTest via FetchContent.

include(FetchContent)

FetchContent_Declare(
    googletest
    GIT_REPOSITORY https://github.com/google/googletest.git
    GIT_TAG v1.14.0
    SYSTEM
)

FetchContent_MakeAvailable(googletest)

enable_testing()
include(GoogleTest)
