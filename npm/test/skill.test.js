const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const test = require("node:test");

const { RECORD_NAME, installSkillTo, sha256, versionNewer } = require("../scripts/skill");

function skillDir() {
  return path.join(fs.mkdtempSync(path.join(os.tmpdir(), "specsync-skill-")), ".claude", "skills", "specsync");
}

function place(dir, content, recordOf, recordVersion) {
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, "SKILL.md"), content);
  if (recordOf !== undefined) {
    const ver = recordVersion ? `# specsync ${recordVersion}\n` : "";
    fs.writeFileSync(path.join(dir, RECORD_NAME), `${sha256(Buffer.from(recordOf))}  SKILL.md\n${ver}`);
  }
}

const NEW = Buffer.from("new skill\n");
const read = (dir, name) => fs.readFileSync(path.join(dir, name), "utf8");

test("fresh install writes the skill and its record", () => {
  const dir = skillDir();
  assert.equal(installSkillTo(dir, NEW, "1.5.0"), "installed");
  assert.equal(read(dir, "SKILL.md"), "new skill\n");
  assert.equal(read(dir, RECORD_NAME), `${sha256(NEW)}  SKILL.md\n# specsync 1.5.0\n`);
});

test("an own older copy is replaced", () => {
  const dir = skillDir();
  place(dir, "old skill\n", "old skill\n");
  assert.equal(installSkillTo(dir, NEW, "1.5.0"), "installed");
  assert.equal(read(dir, "SKILL.md"), "new skill\n");
});

test("an unrecorded copy is replaced and gains a record, as before", () => {
  const dir = skillDir();
  place(dir, "old skill\n");
  assert.equal(installSkillTo(dir, NEW, "1.5.0"), "installed");
  assert.equal(read(dir, RECORD_NAME), `${sha256(NEW)}  SKILL.md\n# specsync 1.5.0\n`);
});

test("an edited copy is kept", () => {
  const dir = skillDir();
  place(dir, "old skill plus my notes\n", "old skill\n");
  assert.equal(installSkillTo(dir, NEW, "1.5.0"), "kept-edited");
  assert.equal(read(dir, "SKILL.md"), "old skill plus my notes\n");
  assert.equal(read(dir, RECORD_NAME), `${sha256(Buffer.from("old skill\n"))}  SKILL.md\n`);
});

test("a copy recorded by a newer specsync is not downgraded", () => {
  const dir = skillDir();
  place(dir, "newer skill\n", "newer skill\n", "2.0.0");
  assert.equal(installSkillTo(dir, NEW, "1.5.0"), "kept-newer");
  assert.equal(read(dir, "SKILL.md"), "newer skill\n");
});

test("a copy recorded by an older specsync is replaced", () => {
  const dir = skillDir();
  place(dir, "old skill\n", "old skill\n", "1.4.0");
  assert.equal(installSkillTo(dir, NEW, "1.5.0"), "installed");
  assert.equal(read(dir, "SKILL.md"), "new skill\n");
});

test("a failed record write leaves the new file unrecorded, no temp files", () => {
  const dir = skillDir();
  place(dir, "old skill\n", "old skill\n");
  const fail = () => {
    throw new Error("disk full");
  };
  assert.equal(installSkillTo(dir, NEW, "1.5.0", { writeRecord: fail }), "installed-unrecorded");
  assert.equal(read(dir, "SKILL.md"), "new skill\n");
  assert.equal(fs.existsSync(path.join(dir, RECORD_NAME)), false);
  assert.deepEqual(fs.readdirSync(dir).filter((n) => n.includes(".tmp-")), []);
});

test("a symlinked SKILL.md or skill directory is kept", () => {
  const elsewhere = fs.mkdtempSync(path.join(os.tmpdir(), "specsync-elsewhere-"));
  const target = path.join(elsewhere, "mine.md");
  fs.writeFileSync(target, "my skill\n");

  const fileDir = skillDir();
  fs.mkdirSync(fileDir, { recursive: true });
  fs.symlinkSync(target, path.join(fileDir, "SKILL.md"));
  assert.equal(installSkillTo(fileDir, NEW, "1.5.0"), "kept-symlink");

  const linkedDir = path.join(elsewhere, "dir");
  fs.mkdirSync(linkedDir);
  const dirLink = skillDir();
  fs.mkdirSync(path.dirname(dirLink), { recursive: true });
  fs.symlinkSync(linkedDir, dirLink);
  assert.equal(installSkillTo(dirLink, NEW, "1.5.0"), "kept-symlink");

  assert.equal(fs.readFileSync(target, "utf8"), "my skill\n");
  assert.deepEqual(fs.readdirSync(linkedDir), []);
});

test("versionNewer compares numeric parts", () => {
  assert.equal(versionNewer("1.10.0", "1.9.0"), true);
  assert.equal(versionNewer("1.4.0", "1.5.0"), false);
  assert.equal(versionNewer("1.5.0", "1.5.0"), false);
});
