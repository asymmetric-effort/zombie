## @file Targets.cmake
## @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.

## @name Targets
## @brief Library and test target definitions for libcoffin.

# Collect source files.
file(GLOB_RECURSE LIBCOFFIN_SOURCES "${CMAKE_CURRENT_SOURCE_DIR}/src/*.cpp")

# Static library target.
add_library(coffin STATIC ${LIBCOFFIN_SOURCES})

target_compile_options(coffin PRIVATE ${LIBCOFFIN_WARNINGS})

target_include_directories(coffin
    PUBLIC
        "${CMAKE_CURRENT_SOURCE_DIR}/include"
)

# Collect test files.
file(GLOB_RECURSE LIBCOFFIN_TESTS "${CMAKE_CURRENT_SOURCE_DIR}/test/*.cpp")

# Test executable target.
if(LIBCOFFIN_TESTS)
    add_executable(coffin_tests ${LIBCOFFIN_TESTS})

    target_compile_options(coffin_tests PRIVATE ${LIBCOFFIN_WARNINGS})

    target_link_libraries(coffin_tests
        PRIVATE
            coffin
            GTest::gtest_main
    )

    gtest_discover_tests(coffin_tests)
endif()
