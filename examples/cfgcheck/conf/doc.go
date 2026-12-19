// Package conf checks the .conf files of the cfgcheck example against a schema built in.
//
// A file has section headers such as "[server]", "key = value" lines and comment lines that start
// with "#". A value is text in double quotes (with \" and \\ as its only escapes), a whole number,
// true or false, or a list of text on one line, such as ["web", "api"]. Keys returns the schema.
//
// Check adds a finding to a yardarm.Report for each thing wrong in a file. Codes is the catalog of
// every code it, and the cfgcheck command, can report.
package conf
