const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const test = require("node:test");

const { RECORD_NAME, installSkillTo, sha256 } = require("../scripts/skill");

function skillDir() {
  return path.join(fs.mkdtempSync(path.join(os.tmpdir(), "specsync-skill-")), ".claude", "skills", "specsync");
}

function place(dir, content, recordOf) {
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, "SKILL.md"), content);
  if (recordOf !== undefined) {
    fs.writeFileSync(path.join(dir, RECORD_NAME), `${sha256(Buffer.from(recordOf))}  SKILL.md\n`);
  }
}

const NEW = Buffer.from("new skill\n");
const read = (dir, name) => fs.readFileSync(path.join(dir, name), "utf8");

test("fresh install writes the skill and its record", () => {
  const dir = skillDir();
  assert.equal(installSkillTo(dir, NEW), "installed");
  assert.equal(read(dir, "SKILL.md"), "new skill\n");
  assert.equal(read(dir, RECORD_NAME), `${sha256(NEW)}  SKILL.md\n`);
});

test("an own older copy is replaced", () => {
  const dir = skillDir();
  place(dir, "old skill\n", "old skill\n");
  assert.equal(installSkillTo(dir, NEW), "installed");
  assert.equal(read(dir, "SKILL.md"), "new skill\n");
});

test("an unrecorded copy is replaced and gains a record, as before", () => {
  const dir = skillDir();
  place(dir, "old skill\n");
  assert.equal(installSkillTo(dir, NEW), "installed");
  assert.equal(read(dir, RECORD_NAME), `${sha256(NEW)}  SKILL.md\n`);
});

test("an edited copy is kept", () => {
  const dir = skillDir();
  place(dir, "old skill plus my notes\n", "old skill\n");
  assert.equal(installSkillTo(dir, NEW), "kept");
  assert.equal(read(dir, "SKILL.md"), "old skill plus my notes\n");
  assert.equal(read(dir, RECORD_NAME), `${sha256(Buffer.from("old skill\n"))}  SKILL.md\n`);
});
