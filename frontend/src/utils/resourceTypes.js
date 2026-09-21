/**
 * Shared knowledge about resource types: the order they appear in and which
 * specification rows describe each kind of device.
 */

export const DECLARED_TYPE_ORDER = ['Server', 'GPU', 'Switch', 'Switch port', 'Storage'];

// Specifications that are recognised but never shown to people booking. The management
// address is for administrators only, and the operating system is chosen by whoever
// books the machine, so advertising the current one would only mislead.
export const HIDDEN_SPEC_KEYS = ['managementAddress', 'operatingSystem'];

const SERVER_SPEC_ROWS = ['processor', 'memory', 'network', 'storage', 'graphics'];

const SPEC_ROWS_BY_TYPE_NAME = {
  server: SERVER_SPEC_ROWS,
  gpu: ['graphics', 'memory', 'network'],
  switch: ['port', 'linkSpeed'],
  'switch port': ['port', 'linkSpeed', 'vlan'],
  storage: ['storage', 'network']
};

/**
 * Finds the display name of a resource's type.
 * @param {Object} resource - The resource
 * @param {Array<Object>} resourceTypes - Every known resource type
 * @param {string} fallbackName - The name used when the type cannot be found
 * @returns {string} The type name
 */
export const resolveTypeName = (resource, resourceTypes, fallbackName) => {
  const declaredType = resourceTypes.find((type) => type.id === resource.typeId);
  return resource.typeName || (declaredType && declaredType.name) || fallbackName;
};

/**
 * Orders type names so the most commonly booked kinds of device come first.
 * @param {Array<string>} typeNames - Type names in any order
 * @returns {Array<string>} A new array in display order
 */
export const sortTypeNames = (typeNames) => {
  const rankOf = (name) => {
    const index = DECLARED_TYPE_ORDER.indexOf(name);
    return index === -1 ? DECLARED_TYPE_ORDER.length : index;
  };
  return [...typeNames].sort(
    (first, second) => rankOf(first) - rankOf(second) || first.localeCompare(second)
  );
};

/**
 * Lists the specification rows shown, always in the same order, for every resource
 * of a type. Fixed rows let people compare machines by reading straight down a column.
 * The address is left out because it is shown beside the resource name.
 * @param {string} typeName - The type name
 * @returns {Array<string>} Specification keys understood by parseSpecs
 */
export const getSpecRowsForType = (typeName) =>
  SPEC_ROWS_BY_TYPE_NAME[(typeName || '').trim().toLowerCase()] || SERVER_SPEC_ROWS;
