## @file CMakeLists.txt
## @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.

## @name libcoffin
## @brief Root CMake configuration for the libcoffin container runtime library.

cmake_minimum_required(VERSION 3.25)

set(CMAKE_CXX_COMPILER "clang++")

project(libcoffin LANGUAGES CXX)

include(cmake/CompilerSettings.cmake)
include(cmake/GoogleTest.cmake)
include(cmake/Targets.cmake)
