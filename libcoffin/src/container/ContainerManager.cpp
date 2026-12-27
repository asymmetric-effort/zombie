/**
 * @file ContainerManager.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Thread-safe container registry implementation.
 */

#include "coffin/container/ContainerManager.h"

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/container/Container.h"
#include "coffin/oci/Bundle.h"

#include <filesystem>
#include <mutex>
#include <string>
#include <unordered_map>
#include <utility>
#include <vector>

namespace coffin::container {

/**
 * @name create
 * @brief Create a container without starting it.
 * @param container_id Unique container identifier.
 * @param bundle_path Path to the OCI bundle directory.
 * @throws coffin::CoffinException if the ID already exists or the bundle is invalid.
 */
void ContainerManager::create(const std::string& container_id, const std::filesystem::path& bundle_path) {
    std::scoped_lock const lock(mutex_);
    if (containers_.contains(container_id)) {
        throw CoffinException("container already exists: " + container_id);
    }
    oci::Bundle bundle(bundle_path);
    containers_.emplace(container_id, Container(container_id, std::move(bundle)));
}

/**
 * @name start
 * @brief Start a previously created container.
 * @param container_id Container identifier.
 * @throws coffin::CoffinException if the container is not found or not in created state.
 */
void ContainerManager::start(const std::string& container_id) {
    std::scoped_lock const lock(mutex_);
    auto entry = findContainer(container_id);
    entry->second.start();
}

/**
 * @name run
 * @brief Create and start a container in one step.
 * @param container_id Unique container identifier.
 * @param bundle_path Path to the OCI bundle directory.
 * @throws coffin::CoffinException if the ID already exists or the bundle is invalid.
 */
void ContainerManager::run(const std::string& container_id, const std::filesystem::path& bundle_path) {
    std::scoped_lock const lock(mutex_);
    if (containers_.contains(container_id)) {
        throw CoffinException("container already exists: " + container_id);
    }
    oci::Bundle bundle(bundle_path);
    auto [entry, inserted] = containers_.emplace(container_id, Container(container_id, std::move(bundle)));
    entry->second.start();
}

/**
 * @name state
 * @brief Return the state of a container as a string.
 * @param container_id Container identifier.
 * @return State string ("created", "running", or "stopped").
 * @throws coffin::CoffinException if the container is not found.
 */
std::string ContainerManager::state(const std::string& container_id) {
    std::scoped_lock const lock(mutex_);
    auto entry = findContainer(container_id);
    return stateToString(entry->second.state());
}

/**
 * @name list
 * @brief Return a list of all container IDs.
 * @return Vector of container ID strings.
 */
std::vector<std::string> ContainerManager::list() {
    std::scoped_lock const lock(mutex_);
    std::vector<std::string> ids;
    ids.reserve(containers_.size());
    for (const auto& [container_id, container] : containers_) {
        ids.push_back(container_id);
    }
    return ids;
}

/**
 * @name kill
 * @brief Send a signal to a container (placeholder).
 * @param container_id Container identifier.
 * @param signal Signal number to send.
 * @throws coffin::CoffinException if the container is not found or not running.
 */
void ContainerManager::kill(const std::string& container_id, int signal) {
    std::scoped_lock const lock(mutex_);
    auto entry = findContainer(container_id);
    entry->second.kill(signal);
}

/**
 * @name remove
 * @brief Remove a container from the registry.
 * @param container_id Container identifier.
 * @param force If true, stop a running container before removing.
 * @throws coffin::CoffinException if the container is not found, or is running and force is false.
 */
void ContainerManager::remove(const std::string& container_id, bool force) {
    std::scoped_lock const lock(mutex_);
    auto entry = findContainer(container_id);
    if (entry->second.state() == ContainerState::Running) {
        if (!force) {
            throw CoffinException("container is running, use force to remove: " + container_id);
        }
        entry->second.stop();
    }
    containers_.erase(entry);
}

/**
 * @name findContainer
 * @brief Look up a container by ID (caller must hold mutex_).
 * @param container_id Container identifier.
 * @return Iterator to the container entry.
 * @throws coffin::CoffinException if the container is not found.
 */
std::unordered_map<std::string, Container>::iterator ContainerManager::findContainer(const std::string& container_id) {
    auto entry = containers_.find(container_id);
    if (entry == containers_.end()) {
        throw CoffinException("container not found: " + container_id);
    }
    return entry;
}

}  // namespace coffin::container
