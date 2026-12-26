/**
 * @file ContainerManager.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Thread-safe container registry for libcoffin.
 */

#ifndef COFFIN_CONTAINER_CONTAINERMANAGER_H
#define COFFIN_CONTAINER_CONTAINERMANAGER_H

#include "coffin/container/Container.h"

#include <filesystem>
#include <mutex>
#include <string>
#include <unordered_map>
#include <vector>

namespace coffin::container {

/**
 * @name ContainerManager
 * @brief Manages a thread-safe collection of containers.
 *
 * Provides the OCI runtime operations (create, start, run, state, list,
 * kill, delete) on a registry of Container objects, protected by a mutex.
 */
class ContainerManager {
public:
    /**
     * @name ContainerManager
     * @brief Default constructor.
     */
    ContainerManager() = default;

    /**
     * @name ~ContainerManager
     * @brief Default destructor.
     */
    ~ContainerManager() = default;

    ContainerManager(const ContainerManager&) = delete;
    ContainerManager& operator=(const ContainerManager&) = delete;
    ContainerManager(ContainerManager&&) = delete;
    ContainerManager& operator=(ContainerManager&&) = delete;

    /**
     * @name create
     * @brief Create a container without starting it.
     * @param container_id Unique container identifier.
     * @param bundle_path Path to the OCI bundle directory.
     * @throws coffin::CoffinException if the ID already exists or the bundle is invalid.
     */
    void create(const std::string& container_id, const std::filesystem::path& bundle_path);

    /**
     * @name start
     * @brief Start a previously created container.
     * @param container_id Container identifier.
     * @throws coffin::CoffinException if the container is not found or not in created state.
     */
    void start(const std::string& container_id);

    /**
     * @name run
     * @brief Create and start a container in one step.
     * @param container_id Unique container identifier.
     * @param bundle_path Path to the OCI bundle directory.
     * @throws coffin::CoffinException if the ID already exists or the bundle is invalid.
     */
    void run(const std::string& container_id, const std::filesystem::path& bundle_path);

    /**
     * @name state
     * @brief Return the state of a container as a string.
     * @param container_id Container identifier.
     * @return State string ("created", "running", or "stopped").
     * @throws coffin::CoffinException if the container is not found.
     */
    [[nodiscard]] std::string state(const std::string& container_id);

    /**
     * @name list
     * @brief Return a list of all container IDs.
     * @return Vector of container ID strings.
     */
    [[nodiscard]] std::vector<std::string> list();

    /**
     * @name kill
     * @brief Send a signal to a container (placeholder).
     * @param container_id Container identifier.
     * @param signal Signal number to send.
     * @throws coffin::CoffinException if the container is not found or not running.
     */
    void kill(const std::string& container_id, int signal);

    /**
     * @name remove
     * @brief Remove a container from the registry.
     * @param container_id Container identifier.
     * @param force If true, stop a running container before removing.
     * @throws coffin::CoffinException if the container is not found, or is running and force is false.
     */
    void remove(const std::string& container_id, bool force);

private:
    /**
     * @name findContainer
     * @brief Look up a container by ID (caller must hold mutex_).
     * @param container_id Container identifier.
     * @return Iterator to the container entry.
     * @throws coffin::CoffinException if the container is not found.
     */
    std::unordered_map<std::string, Container>::iterator findContainer(const std::string& container_id);

    std::mutex mutex_;                                       ///< Protects the container registry.
    std::unordered_map<std::string, Container> containers_;  ///< Container registry keyed by ID.
};

}  // namespace coffin::container

#endif  // COFFIN_CONTAINER_CONTAINERMANAGER_H
