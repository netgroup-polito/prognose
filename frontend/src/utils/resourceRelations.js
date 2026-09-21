/**
 * Helpers describing how resources relate to one another.
 */

/**
 * Finds the resources attached to the given resource.
 * A child is recognised both by being listed in the resource's subResourceIds and by
 * pointing at the resource through its own parentId, because the resource list can
 * come back with an empty subResourceIds even when children exist.
 * @param {Object} resource - The resource whose children are wanted
 * @param {Array<Object>} allResources - Every resource known to the caller
 * @returns {Array<Object>} The attached resources, empty when there are none
 */
export const findChildResources = (resource, allResources) => {
  if (!resource) return [];
  const listedIds = resource.subResourceIds || [];
  return allResources.filter(
    (candidate) =>
      candidate.id !== resource.id && (candidate.parentId === resource.id || listedIds.includes(candidate.id))
  );
};

/**
 * Finds the resources a booking also takes when it books the given resource.
 * Booking a parent takes its children with it, and booking a child takes the
 * parent and the parent's other children.
 * @param {Object} resource - The resource being booked
 * @param {Array<Object>} allResources - Every resource known to the caller
 * @returns {Array<Object>} The other resources affected, empty when the resource stands alone
 */
export const findAffectedResources = (resource, allResources) => {
  if (!resource) return [];

  const children = findChildResources(resource, allResources);
  if (children.length > 0) return children;

  if (resource.parentId) {
    const parent = allResources.find((candidate) => candidate.id === resource.parentId);
    if (!parent) return [];
    const siblings = findChildResources(parent, allResources).filter((candidate) => candidate.id !== resource.id);
    return [parent, ...siblings];
  }

  return [];
};

/**
 * Collects the identifiers of the resources affected alongside the given resource.
 * @param {Object} resource - The resource being booked
 * @param {Array<Object>} allResources - Every resource known to the caller
 * @returns {Array<number>} Identifiers of the affected resources
 */
export const findAffectedResourceIds = (resource, allResources) =>
  findAffectedResources(resource, allResources).map((affected) => affected.id);

/**
 * Collects the resources whose own bookings genuinely occupy this one.
 * Only the parent and the children count: booking a switch takes all of its ports,
 * and booking a port takes the switch. Siblings stay independent, which is why this
 * is narrower than findAffectedResources.
 * @param {Object} resource - The resource whose lane is being drawn
 * @param {Array<Object>} allResources - Every resource known to the caller
 * @returns {Array<number>} Identifiers of the linked resources
 */
export const findLinkedResourceIds = (resource, allResources) => {
  if (!resource) return [];
  const linked = new Set(findChildResources(resource, allResources).map((child) => child.id));
  if (resource.parentId) linked.add(resource.parentId);
  return [...linked].filter((identifier) =>
    allResources.some((candidate) => candidate.id === identifier)
  );
};
