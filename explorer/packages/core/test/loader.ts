// The tests' loader, which no page runs: it is handed a DuckDB handle and the bytes of the rule
// files, registers each file under its own name and reads it through read_json.
// It opens no database, reads no URL and fetches nothing (web.structure.1), so the
// same code runs under node in the tests and in the browser. Whoever calls it gets
// the bytes and opens the database.

/** The part of a DuckDB database the loader uses: it holds the registered files. */
export interface LoaderDatabase {
  registerFileBuffer(name: string, bytes: Uint8Array): void | Promise<void>;
}

/** The part of a DuckDB connection the loader uses. The result is not read here. */
export interface LoaderConnection {
  query(sql: string): unknown;
}

/** One rule file: its name inside DuckDB's file system and its bytes. */
export interface RuleFile {
  readonly path: string;
  readonly bytes: Uint8Array;
}

/**
 * One table, read from one or more JSON-lines files (a table may span a folder of
 * files). `columns` names each column's type; give it when a file can be empty or a
 * column can be null in every line, where read_json cannot infer a type.
 */
export interface TableSource {
  readonly table: string;
  readonly files: readonly RuleFile[];
  readonly columns?: Readonly<Record<string, string>>;
  /** A column the files do not hold: the rows are numbered from 1 in line order. */
  readonly numbered?: string;
}

const identifier = /^[a-z][a-z0-9_]*$/;
const columnType = /^[A-Za-z][A-Za-z0-9_ ]*(\([0-9, ]+\))?(\[\])*$/;

function literal(text: string): string {
  return `'${text.replaceAll("'", "''")}'`;
}

function checkIdentifier(kind: string, name: string): void {
  if (!identifier.test(name)) {
    throw new Error(
      `loader: ${kind} ${JSON.stringify(name)} is not a lowercase name`,
    );
  }
}

/** The SQL that creates one table from its files. Exported so a test can read it. */
export function tableSql(source: TableSource): string {
  checkIdentifier("table", source.table);
  if (source.files.length === 0) {
    throw new Error(`loader: table ${source.table} has no file`);
  }
  const paths = source.files.map((file) => literal(file.path)).join(", ");
  let options = "format = 'newline_delimited'";
  if (source.columns !== undefined) {
    const entries = Object.entries(source.columns);
    if (entries.length === 0) {
      throw new Error(`loader: table ${source.table} names no column`);
    }
    const columns = entries.map(([name, type]) => {
      checkIdentifier("column", name);
      if (!columnType.test(type)) {
        throw new Error(
          `loader: column ${name} has the type ${JSON.stringify(type)}`,
        );
      }
      // quoted: a column may be a word of SQL, as "at" is.
      return `${literal(name)}: ${literal(type)}`;
    });
    options += `, columns = {${columns.join(", ")}}`;
  }
  let select = "*";
  if (source.numbered !== undefined) {
    checkIdentifier("column", source.numbered);
    select = `row_number() OVER () AS ${source.numbered}, *`;
  }
  return `CREATE OR REPLACE TABLE ${source.table} AS SELECT ${select} FROM read_json([${paths}], ${options})`;
}

/**
 * Registers every file, then creates every table. The tables come back in the order
 * given. A failure names the table; the cause is DuckDB's own error.
 */
export async function loadRuleFiles(
  database: LoaderDatabase,
  connection: LoaderConnection,
  sources: readonly TableSource[],
): Promise<readonly string[]> {
  const statements = sources.map((source) => ({
    table: source.table,
    sql: tableSql(source),
  }));
  const seen = new Set<string>();
  for (const source of sources) {
    for (const file of source.files) {
      if (seen.has(file.path)) {
        throw new Error(`loader: the file ${file.path} is given twice`);
      }
      seen.add(file.path);
      await database.registerFileBuffer(file.path, file.bytes);
    }
  }
  for (const statement of statements) {
    try {
      await connection.query(statement.sql);
    } catch (cause) {
      throw new Error(`loader: table ${statement.table} did not load`, {
        cause,
      });
    }
  }
  return statements.map((statement) => statement.table);
}
