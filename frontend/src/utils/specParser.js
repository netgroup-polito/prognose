/**
 * Reads the free-text specifications of a resource into labelled values.
 *
 * The preferred way to write specifications is as labelled pairs separated by
 * semicolons, for example "cpu: 2 x AMD EPYC 7763; ram: 512 GB; ip: 10.0.12.11".
 * A label may be repeated when a machine has different devices of the same kind,
 * such as "net: 2 x Intel E810 25GbE; net: 1 x Mellanox CX-6 100GbE", and each one is
 * kept as its own item. Older entries written as a comma list, such as
 * "16GB RAM, 4 CPUs, 1TB SSD", are recognised too, and anything that cannot be read is
 * kept as plain text so that no information is ever hidden.
 */

const SPEC_FIELDS = [
  { key: 'address', names: ['ip', 'ipv4', 'ipv6', 'address', 'hostname'] },
  { key: 'managementAddress', names: ['bmc', 'ipmi', 'idrac', 'ilo', 'management'] },
  { key: 'processor', names: ['cpu', 'cpus', 'processor'] },
  { key: 'memory', names: ['ram', 'memory', 'mem'] },
  { key: 'graphics', names: ['gpu', 'gpus', 'graphics', 'accelerator', 'fpga'] },
  { key: 'network', names: ['net', 'nic', 'nics', 'network'] },
  { key: 'storage', names: ['disk', 'disks', 'storage', 'ssd', 'nvme', 'hdd'] },
  { key: 'operatingSystem', names: ['os', 'operating system'] },
  { key: 'port', names: ['port', 'ports', 'interface'] },
  { key: 'linkSpeed', names: ['speed', 'link speed'] },
  { key: 'vlan', names: ['vlan', 'vlans'] }
];

export const IDENTIFIER_SPEC_KEYS = ['address', 'managementAddress', 'port', 'vlan'];

const OLDER_COMMA_LIST_PATTERNS = [
  { key: 'memory', pattern: /^(\d+(?:\.\d+)?)\s*(GB|TB)\s*RAM$/i, format: (found) => `${found[1]} ${found[2].toUpperCase()}` },
  { key: 'processor', pattern: /^(\d+)\s*CPUs?$/i, format: (found) => `${found[1]} CPUs` },
  { key: 'storage', pattern: /^(\d+(?:\.\d+)?)\s*(GB|TB)\s*(SSD|HDD|NVMe)$/i, format: (found) => `${found[1]} ${found[2].toUpperCase()} ${found[3]}` },
  { key: 'graphics', pattern: /^(\d+)\s*GB\s*VRAM$/i, format: (found) => `${found[1]} GB VRAM` },
  { key: 'linkSpeed', pattern: /^(\d+)\s*Gbps$/i, format: (found) => `${found[1]} Gbps` },
  { key: 'port', pattern: /^(\d+)\s*ports$/i, format: (found) => `${found[1]} ports` }
];

const createEmptyResult = () => ({ values: {}, extras: [], remainingText: null });

const addItem = (values, key, item) => {
  values[key] = [...(values[key] || []), item];
};

const findFieldKey = (label) => {
  const normalisedLabel = label.trim().toLowerCase();
  const field = SPEC_FIELDS.find((candidate) => candidate.names.includes(normalisedLabel));
  return field ? field.key : null;
};

const parseLabelledPairs = (text) => {
  const result = createEmptyResult();
  const unreadableParts = [];

  text
    .split(';')
    .map((part) => part.trim())
    .filter(Boolean)
    .forEach((part) => {
      const separatorIndex = part.indexOf(':');
      const label = separatorIndex > 0 ? part.slice(0, separatorIndex).trim() : '';
      const value = separatorIndex > 0 ? part.slice(separatorIndex + 1).trim() : '';
      if (!label || !value) {
        unreadableParts.push(part);
        return;
      }
      const key = findFieldKey(label);
      if (key) {
        addItem(result.values, key, value);
      } else {
        result.extras.push({ label, value });
      }
    });

  result.remainingText = unreadableParts.length > 0 ? unreadableParts.join('; ') : null;
  return result;
};

const parseOlderCommaList = (text) => {
  const result = createEmptyResult();
  const unreadableParts = [];

  text
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean)
    .forEach((part) => {
      const recognised = OLDER_COMMA_LIST_PATTERNS
        .map((candidate) => ({ candidate, found: part.match(candidate.pattern) }))
        .find(({ found }) => found);
      if (recognised) {
        addItem(result.values, recognised.candidate.key, recognised.candidate.format(recognised.found));
      } else {
        unreadableParts.push(part);
      }
    });

  result.remainingText = unreadableParts.length > 0 ? unreadableParts.join(', ') : null;
  return result;
};

/**
 * Reads a specifications text into labelled values.
 * @param {string} specsText - The resource's specifications field
 * @returns {{values: Object<string, Array<string>>, extras: Array<{label: string, value: string}>, remainingText: string|null}}
 *   Recognised items grouped by field, labelled pairs with an unfamiliar label, and any text that could not be read
 */
export const parseSpecs = (specsText) => {
  const text = (specsText || '').trim();
  if (!text) return createEmptyResult();
  if (text.includes(':')) return parseLabelledPairs(text);

  const olderList = parseOlderCommaList(text);
  if (Object.keys(olderList.values).length > 0) return olderList;
  return { ...createEmptyResult(), remainingText: text };
};

/**
 * Builds a short one-line description from parsed specifications.
 * Items of the same kind are joined with a plus sign so they read as one category.
 * @param {Object} parsedSpecs - A result of parseSpecs
 * @param {number} [partLimit=3] - The most categories to include
 * @returns {string} The description, or an empty string when nothing is known
 */
export const summarizeSpecs = (parsedSpecs, partLimit = 3) => {
  const summaryOrder = ['graphics', 'processor', 'memory', 'storage', 'port', 'linkSpeed', 'network'];
  const parts = summaryOrder
    .map((key) => (parsedSpecs.values[key] || []).join(' + '))
    .filter(Boolean)
    .slice(0, partLimit);
  if (parts.length === 0) return parsedSpecs.remainingText || '';
  return parts.join(', ');
};
