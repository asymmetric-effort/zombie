/**
 * @file ContainerManager.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Thread-safe container registry implementation.
 */

#include "coffin/container/ContainerManager.h"
#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/oci/Bundle.h"

namespace coffin::container {

/**
 * @name create
 * @brief Create a container without starting it.
 * @param id Unique container identifier.
 * @param bundle_path Path to the OCI bundle directory.
 * @throws coffin::CoffinException if the ID already exists or the bundle is invalid.
 */
void ContainerManager::create(const std::string& id, const std::string& bundle_path) {
    std::lock_guard<std::mutex> lock(mutex_);
    if (containers_.contains(id)) {
        throw CoffinException("container already exists: " + id);
    }
    oci::Bundle bundle(bundle_path);
    containers_.emplace(id, Container(id, std::move(bundle)));
}

/**
 * @name start
 * @brief Start a previously created container.
 * @param id Container identifier.
 * @throws coffin::CoffinException if the container is not found or not in created state.
 */
void ContainerManager::start(const std::string& id) {
    std::lock_guard<std::mutex> lock(mutex_);
    auto it = findContainer(id);
    it->second.start();
}

/**
 * @name run
 * @brief Create and start a container in one step.
 * @param id Unique container identifier.
 * @param bundle_path Path to the OCI bundle directory.
 * @throws coffin::CoffinException if the ID already exists or the bundle is invalid.
 */
void ContainerManager::run(const std::string& id, const std::string& bundle_path) {
    std::lock_guard<std::mutex> lock(mutex_);
    if (containers_.contains(id)) {
        throw CoffinException("container already exists: " + id);
    }
    oci::Bundle bundle(bundle_path);
    auto [it, inserted] = containers_.emplace(id, Container(id, std::move(bundle)));
    it->second.start();
}

/**
 * @name state
 * @brief Return the state of a container as a string.
 * @param id Container identifier.
 * @return State string ("created", "running", or "stopped").
 * @throws coffin::CoffinException if the container is not found.
 */
std::string ContainerManager::state(const std::string& id) {
    std::lock_guard<std::mutex> lock(mutex_);
    auto it = findContainer(id);
    return stateToString(it->second.state());
}

/**
 * @name list
 * @brief Return a list of all container IDs.
 * @return Vector of container ID strings.
 */
std::vector<std::string> ContainerManager::list() {
    std::lock_guard<std::mutex> lock(mutex_);
    std::vector<std::string> ids;
    ids.reserve(containers_.size());
    for (const auto& [id, container] : containers_) {
        ids.push_back(id);
    }
    return ids;
}

/**
 * @name kill
 * @brief Send a signal to a container (placeholder).
 * @param id Container identifier.
 * @param signal Signal number to send.
 * @throws coffin::CoffinException if the container is not found or not running.
 */
void ContainerManager::kill(const std::string& id, int signal) {
    std::lock_guard<std::mutex> lock(mutex_);
    auto it = findContainer(id);
    it->second.kill(signal);
}

/**
 * @name remove
 * @brief Remove a container from the registry.
 * @param id Container identifier.
 * @param force If true, stop a running container before removing.
 * @throws coffin::CoffinException if the container is not found, or is running and force is false.
 */
void ContainerManager::remove(const std::string& id, bool force) {
    std::lock_guard<std::mutex> lock(mutex_);
    auto it = findContainer(id);
    if (it->second.state() == ContainerState::Running) {
        if (!force) {
            throw CoffinException("container is running, use force to remove: " + id);
        }
        it->second.stop();
    }
    containers_.erase(it);
}

/**
 * @name findContainer
 * @brief Look up a container by ID (caller must hold mutex_).
 * @param id Container identifier.
 * @return Iterator to the container entry.
 * @throws coffin::CoffinException if the container is not found.
 */
std::unordered_map<std::string, Container>::iterator
ContainerManager::findContainer(const std::string& id) {
    auto it = containers_.find(id);
    if (it == containers_.end()) {
        throw CoffinException("container not found: " + id);
    }
    return it;
}

} // namespace coffin::container
