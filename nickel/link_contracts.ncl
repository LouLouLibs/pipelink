# Nickel contracts for pipelink configs.
#
# Shipped with pipelink (https://github.com/louloulibs/pipelink) and versioned with it:
# each release attaches this file, so a project can pin the copy matching its pipelink.
#
#   let link_contracts = import "link_contracts.ncl" in
#   { X | link_contracts.link = 'file { ... } } |> link_contracts.serialize_records
#
# target.mode (pipelink >= 0.3.0): "symlink" (default) or "copy"; not available on 'dir.

# --------------------------------------------------------------------------------------------------
# merge_file_from_src ...
# --- merge the file variable from the source to the target if it exists
# ---  and still provide sane default
let merge_file_from_src = fun source =>
  (if std.record.has_field "file" source then
     { file | default = source.file }
  else {})
  & { folder | default = "folder_tgt_default" }
in

# Create a contract to be a union type String or Array String
let
StringOrArrayOfString =
  std.contract.any_of[
    String, Array String
  ]
  # std.contract.from_predicate (
  #   fun value =>
  #     std.is_string value
  #     || (std.is_array value
  #         && std.array.all std.is_string value)
  #   )
in
# how the target is materialized: a symlink (default) or a regular-file copy
let TargetMode = std.contract.from_predicate (fun value => value == "symlink" || value == "copy") in
let DirMode = std.contract.custom (fun _label value =>
  if value == "symlink" then 'Ok value
  else 'Error { message = "target.mode = \"copy\" is not supported for 'dir entries; list the files with 'files" }
) in
# --------------------------------------------------------------------------------------------------


# --------------------------------------------------------------------------------------------------
# PRIMITIVEs
let metadata_type = {
  type | String | optional,
  description | String | optional,
  generated_by | StringOrArrayOfString | optional,
  used_by | StringOrArrayOfString | optional,
  license | String | optional,
}
in

let link_enums = [|

  'file {
    metadata = { type | String | default = "file" } | metadata_type,
    source = {
      file | String | default = "file_src_default.txt",
      directory | String | default = "dir_src_default",
      task | String | optional
    },
    target = {
      file | String | default = source.file,
      directory | String | default = "dir_tgt_default",
      mode | TargetMode | optional,   # "symlink" (default) or "copy"
    }
  },

  'files {
    metadata = { type | String | default = "files" } | metadata_type,
    source = {
      file | Array String | default = ["file_src_default.txt"],
      directory | String | default = "dir_src_default",
      task | String | optional
    },
    target = {
      file | Array String | default = source.file,
      directory | String | default = "dir_tgt_default",
      mode | TargetMode | optional,   # "symlink" (default) or "copy"
    }
  },

  # remote file pulled into the pipelink cache (pipelink >= 0.2.0: `pipelink pull`)
  'remote {
    metadata = { type | String | default = "remote" } | metadata_type,
    source = {
      uri | String,                 # rclone remote:path or https:// URL
      sha256 | String | optional,   # pins the version; strongly recommended
      cache | String | optional,    # default $PIPELINK_CACHE or ~/.cache/pipelink
    },
    target = {
      file | String | optional,     # default: basename of uri
      directory | String | default = "dir_tgt_default",
      mode | TargetMode | optional, # "symlink" (default) or "copy" (copied from the cache)
    }
  },

  'dir {
    metadata = { type | String | default = "directory" } | metadata_type,
    source = {
      directory | String | default = "dir_src_default",
      task | String | optional
    },
    target = {
      # this is pointless if we do a symlink which is why splitting task is useful ...
      # let's see how we do with the python ...
      directory | String | default = source.directory,
      mode | DirMode | optional,      # only "symlink": pipelink does not copy directories
    }
  }

|]

in
# --------------------------------------------------------------------------------------------------




# --------------------------------------------------------------------------------------------------
# serialize records ... careful this is brittle because only works with structure above ...
let _serialize_records = fun records =>

  records


  # remove the temporary not_exported environment
  # I could not find a way to filter not_exported
  |> std.record.filter (fun _name x => _name != "env")  # remove the env


  # prep serialization ... convert all enum variants to pure records tag and arg
  |> std.record.map_values (fun x => std.enum.to_tag_and_arg x)

  # ARG PART
  # move source and target up
  |> std.record.map_values (fun x => std.record.insert_with_opts "source" x.arg.source x)
  |> std.record.map_values (fun x => std.record.insert_with_opts "target" x.arg.target x)

  # metadata is merged with existing .
  |> std.record.map_values (fun x => std.record.insert_with_opts "metadata" x.arg.metadata x)

  # ... cleaning up remove old arg and tag fields ...
  # careful: if we did not copy everything above (all the fields), data will be lost
  # there is no loop over all the fields so moving records is done by hand here ... brittle
  |> std.record.map_values (fun x => std.record.remove_with_opts "arg" x)
  |> std.record.map_values (fun x => std.record.remove_with_opts "tag" x)
in
# --------------------------------------------------------------------------------------------------


# --------------------------------------------------------------------------------------------------
# EXPORT
{

  link = link_enums,
  serialize_records = _serialize_records,

}
# --------------------------------------------------------------------------------------------------